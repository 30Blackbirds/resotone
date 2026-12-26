package e2efake

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwa"
	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"
)

// Provider is an OpenID Connect provider for tests. Its sign-in page asks for
// an email address and a name and signs in whoever is typed, with the address
// marked verified; "Cancel" answers access_denied, as a person who backs out
// at a real provider does. It issues an ID token for the editor (audience: the
// client id) and an access token for the API (audience: Audience), both RS256.
// Asked for acr_values=mfa it also offers a second step, which the person may
// skip, and says in `amr` what was used.
type Provider struct {
	Issuer   string
	ClientID string
	Audience string
	// Redirects are the addresses registered for the client. As at a real
	// provider, sign-in and sign-out go to one of these, exactly as written.
	Redirects []string

	key   jwk.Key
	pub   jwk.Set
	now   func() time.Time
	mu    sync.Mutex
	codes map[string]grant
}

// grant is what an authorization code stands for until it is exchanged.
type grant struct {
	redirect, nonce, challenge, email, name string
	secondStep                              bool
	expires                                 time.Time
}

// NewProvider makes a provider with a fresh signing key.
func NewProvider(issuer, clientID, audience string, redirects ...string) (*Provider, error) {
	raw, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, err
	}
	key, err := jwk.FromRaw(raw)
	if err != nil {
		return nil, err
	}
	_ = key.Set(jwk.KeyIDKey, "e2efake")
	_ = key.Set(jwk.AlgorithmKey, jwa.RS256)
	pub, err := jwk.PublicSetOf(jwk.NewSet())
	if err != nil {
		return nil, err
	}
	pk, err := key.PublicKey()
	if err != nil {
		return nil, err
	}
	_ = pub.AddKey(pk)
	return &Provider{
		Issuer: strings.TrimRight(issuer, "/"), ClientID: clientID, Audience: audience, Redirects: redirects,
		key: key, pub: pub, now: time.Now, codes: map[string]grant{},
	}, nil
}

// registered returns the registered address equal to asked, or "".
func (p *Provider) registered(asked string) string {
	for _, r := range p.Redirects {
		if r == asked {
			return r
		}
	}
	return ""
}

// Handler serves the provider's endpoints.
func (p *Provider) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /jwks", p.jwks)
	mux.HandleFunc("GET /authorize", p.authorizePage)
	mux.HandleFunc("POST /authorize", p.authorize)
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /logout", p.logout)
	mux.HandleFunc("POST /logout", p.logout)
	return mux
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (p *Provider) discovery(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                p.Issuer,
		"authorization_endpoint":                p.Issuer + "/authorize",
		"token_endpoint":                        p.Issuer + "/token",
		"jwks_uri":                              p.Issuer + "/jwks",
		"end_session_endpoint":                  p.Issuer + "/logout",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"client_secret_basic", "client_secret_post"},
		"scopes_supported":                      []string{"openid", "profile", "email"},
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, p.pub) }

var signInPage = template.Must(template.New("sign-in").Parse(`<!doctype html>
<html lang="en"><head><meta charset="utf-8"><title>Test identity provider</title></head>
<body><main>
<h1>Test identity provider</h1>
<form method="post" action="/authorize">
{{range $k, $v := .Hidden}}<input type="hidden" name="{{$k}}" value="{{$v}}">
{{end}}<p><label for="email">Email</label> <input id="email" name="email" type="email" required></p>
<p><label for="name">Name</label> <input id="name" name="name"></p>
<p><button name="decision" value="allow">Sign in</button>
{{if .SecondStep}}<button name="decision" value="second-step">Sign in with a second step</button>
{{end}}<button name="decision" value="deny" formnovalidate>Cancel</button></p>
</form></main></body></html>`))

// authorizePage checks the request the editor sent and shows the form that
// stands in for the provider's sign-in.
func (p *Provider) authorizePage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("client_id") != p.ClientID || q.Get("response_type") != "code" ||
		p.registered(q.Get("redirect_uri")) == "" || q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") == "" {
		http.Error(w, "invalid authorization request", http.StatusBadRequest)
		return
	}
	hidden := map[string]string{}
	for _, k := range []string{"redirect_uri", "state", "nonce", "code_challenge"} {
		hidden[k] = q.Get(k)
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_ = signInPage.Execute(w, map[string]any{"Hidden": hidden, "SecondStep": q.Get("acr_values") == "mfa"})
}

func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	f := r.PostForm
	redirect := p.registered(f.Get("redirect_uri"))
	back, err := url.Parse(redirect)
	if err != nil || redirect == "" {
		http.Error(w, "bad redirect_uri", http.StatusBadRequest)
		return
	}
	q := back.Query()
	q.Set("state", f.Get("state"))
	q.Set("iss", p.Issuer)
	secondStep := f.Get("decision") == "second-step"
	if (f.Get("decision") != "allow" && !secondStep) || f.Get("email") == "" {
		q.Set("error", "access_denied")
	} else {
		code := randomToken()
		p.mu.Lock()
		p.codes[code] = grant{
			redirect: redirect, nonce: f.Get("nonce"), challenge: f.Get("code_challenge"),
			email: strings.ToLower(strings.TrimSpace(f.Get("email"))), name: strings.TrimSpace(f.Get("name")),
			secondStep: secondStep, expires: p.now().Add(time.Minute),
		}
		p.mu.Unlock()
		q.Set("code", code)
	}
	back.RawQuery = q.Encode()
	http.Redirect(w, r, back.String(), http.StatusFound)
}

// token exchanges a code once, checking the redirect URI, the client and the
// PKCE verifier.
func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	f := r.PostForm
	client, _, ok := r.BasicAuth()
	if !ok {
		client = f.Get("client_id")
	}
	p.mu.Lock()
	g, found := p.codes[f.Get("code")]
	delete(p.codes, f.Get("code"))
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(f.Get("code_verifier")))
	switch {
	case f.Get("grant_type") != "authorization_code" || client != p.ClientID:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unauthorized_client"})
		return
	case !found || p.now().After(g.expires) || g.redirect != f.Get("redirect_uri") ||
		base64.RawURLEncoding.EncodeToString(sum[:]) != g.challenge:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant"})
		return
	}
	idToken, err := p.sign(g, p.ClientID, map[string]any{"nonce": g.nonce})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}
	access, err := p.sign(g, p.Audience, nil)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": access, "id_token": idToken, "token_type": "Bearer", "expires_in": 3600,
	})
}

// Subject is the stable subject the provider gives an address.
func Subject(email string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(email)))
	return "e2e-" + hex.EncodeToString(sum[:8])
}

func (p *Provider) sign(g grant, audience string, extra map[string]any) (string, error) {
	now := p.now()
	amr := []string{"pwd"}
	if g.secondStep {
		amr = append(amr, "otp")
	}
	b := jwt.NewBuilder().
		Issuer(p.Issuer).Subject(Subject(g.email)).Audience([]string{audience}).
		IssuedAt(now).Expiration(now.Add(time.Hour)).
		Claim("email", g.email).Claim("email_verified", true).Claim("amr", amr)
	if g.name != "" {
		b = b.Claim("name", g.name)
	}
	for k, v := range extra {
		b = b.Claim(k, v)
	}
	tok, err := b.Build()
	if err != nil {
		return "", err
	}
	signed, err := jwt.Sign(tok, jwt.WithKey(jwa.RS256, p.key))
	return string(signed), err
}

// logout ends nothing (the provider keeps no session) and returns to where
// the editor asked to go: in the query of a browser's GET, or in the form a
// server POSTs, as Studio's does.
func (p *Provider) logout(w http.ResponseWriter, r *http.Request) {
	asked := r.FormValue("post_logout_redirect_uri")
	if asked == "" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	to := p.registered(asked)
	if to == "" {
		http.Error(w, "post_logout_redirect_uri is not registered", http.StatusBadRequest)
		return
	}
	http.Redirect(w, r, to, http.StatusFound)
}

func randomToken() string {
	var b [24]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}
