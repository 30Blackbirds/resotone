package e2efake

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/smtp"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/lestrrat-go/jwx/v2/jwk"
	"github.com/lestrrat-go/jwx/v2/jwt"

	"github.com/30blackbirds/resotone/internal/testfake"
)

var (
	reader = testfake.Person(3)
	writer = testfake.Person(4)
)

func TestMailboxKeepsMailPerAddressWithLinks(t *testing.T) {
	b := NewMailbox()
	b.Add(strings.ToUpper(reader.Email), "Confirm", "Open https://studio.test/confirm#abc to confirm.\nThanks")
	b.Add(writer.Email, "Other", "no link")
	got := b.For(reader.Email)
	if len(got) != 1 || got[0].Subject != "Confirm" || len(got[0].Links) != 1 || got[0].Links[0] != "https://studio.test/confirm#abc" {
		t.Fatalf("For(reader) = %+v", got)
	}
	if n := len(b.For(testfake.Person(5).Email)); n != 0 {
		t.Fatalf("unknown address has %d mails", n)
	}
}

func TestMailboxHTTP(t *testing.T) {
	b := NewMailbox()
	b.Add(reader.Email, "S", "B")
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mail?to="+url.QueryEscape(reader.Email), nil))
	var mails []Mail
	if err := json.Unmarshal(rec.Body.Bytes(), &mails); err != nil || len(mails) != 1 {
		t.Fatalf("GET /mail = %d %s", rec.Code, rec.Body)
	}
	rec = httptest.NewRecorder()
	b.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/mail", nil))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("GET /mail without to = %d", rec.Code)
	}
}

// The sink receives what net/smtp sends, decodes a Q-encoded subject and a
// quoted-printable body, and files one copy per recipient.
func TestSMTPSinkReceivesAndDecodes(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	box := NewMailbox()
	done := make(chan error, 1)
	go func() { done <- (&SMTPSink{Box: box, Logger: slog.New(slog.DiscardHandler)}).Serve(ctx, l) }()

	msg := "Subject: =?utf-8?q?Bekr=C3=A6ft?=\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\n" +
		"Open https://studio.test/confirm#=\r\nabc\r\n"
	if err := smtp.SendMail(l.Addr().String(), nil, writer.Email, []string{reader.Email, writer.Email}, []byte(msg)); err != nil {
		t.Fatal(err)
	}
	got := box.For(reader.Email)
	if len(got) != 1 || got[0].Subject != "Bekræft" || got[0].Links[0] != "https://studio.test/confirm#abc" {
		t.Fatalf("mail = %+v", got)
	}
	if len(box.For(writer.Email)) != 1 {
		t.Fatal("second recipient got nothing")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Serve after cancel = %v", err)
	}
}

func TestSMTPSinkProtocolErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	box := NewMailbox()
	go func() { _ = (&SMTPSink{Box: box, Logger: slog.New(slog.DiscardHandler)}).Serve(ctx, l) }()
	c, err := net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	buf := make([]byte, 512)
	say := func(line string) string {
		if line != "" {
			_, _ = c.Write([]byte(line + "\r\n"))
		}
		n, _ := c.Read(buf)
		return string(buf[:n])
	}
	for _, step := range []struct{ send, want string }{
		{"", "220"},
		{"HELO x", "250"},
		{"DATA", "503"},
		{"RCPT TO:nobody", "501"},
		{"MAIL FROM:<a@b>", "250"},
		{"NOOP", "250"},
		{"RSET", "250"},
		{"VRFY x", "502"},
		{"RCPT TO:<" + reader.Email + ">", "250"},
		{"DATA", "354"},
		{"not a header line\r\n.", "554"},
		{"QUIT", "221"},
	} {
		if got := say(step.send); !strings.HasPrefix(got, step.want) {
			t.Fatalf("%q -> %q, want %s", step.send, got, step.want)
		}
	}
	if len(box.For(reader.Email)) != 0 {
		t.Fatal("an unreadable message was stored")
	}
}

func pkce() (verifier, challenge string) {
	verifier = randomToken() + randomToken()
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

func noRedirect() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// The whole code flow as the editor runs it: discovery, the sign-in page, a
// code, the exchange with PKCE, and tokens that verify against the key set.
// get fetches a page and returns its status and its body.
func get(t *testing.T, target string) (int, []byte) {
	t.Helper()
	res, err := http.Get(target)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

// sendsTo posts a form and returns the address the answer redirects to.
func sendsTo(t *testing.T, target string, form url.Values) *url.URL {
	t.Helper()
	res, err := noRedirect().PostForm(target, form)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	to, err := res.Location()
	if err != nil {
		t.Fatal(err)
	}
	return to
}

func TestProviderCodeFlow(t *testing.T) {
	srv := httptest.NewServer(nil)
	defer srv.Close()
	p, err := NewProvider(srv.URL+"/", "studio", "api", "https://studio.test/cb")
	if err != nil {
		t.Fatal(err)
	}
	srv.Config.Handler = p.Handler()

	var meta map[string]any
	_, discovery := get(t, srv.URL+"/.well-known/openid-configuration")
	_ = json.Unmarshal(discovery, &meta)
	if meta["issuer"] != srv.URL || meta["jwks_uri"] != srv.URL+"/jwks" {
		t.Fatalf("discovery = %v", meta)
	}

	verifier, challenge := pkce()
	q := url.Values{
		"client_id": {"studio"}, "response_type": {"code"}, "redirect_uri": {"https://studio.test/cb"},
		"state": {"st"}, "nonce": {"nn"}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}
	status, page := get(t, srv.URL+"/authorize?"+q.Encode())
	if status != http.StatusOK || !strings.Contains(string(page), `value="nn"`) {
		t.Fatalf("authorize page = %d %s", status, page)
	}

	form := url.Values{
		"redirect_uri": {"https://studio.test/cb"}, "state": {"st"}, "nonce": {"nn"},
		"code_challenge": {challenge}, "email": {strings.ToUpper(reader.Email)}, "name": {reader.Name}, "decision": {"allow"},
	}
	back := sendsTo(t, srv.URL+"/authorize", form)
	code := back.Query().Get("code")
	if code == "" || back.Query().Get("state") != "st" || back.Query().Get("iss") != srv.URL {
		t.Fatalf("redirect = %s", back)
	}

	exchange := func(code, verifier string) (int, []byte) {
		req, _ := http.NewRequest(http.MethodPost, srv.URL+"/token", strings.NewReader(url.Values{
			"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {"https://studio.test/cb"}, "code_verifier": {verifier},
		}.Encode()))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.SetBasicAuth("studio", "secret")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		return res.StatusCode, body
	}
	if status, _ := exchange(code, "wrong"); status != http.StatusBadRequest {
		t.Fatalf("wrong verifier = %d", status)
	}
	if status, _ := exchange(code, verifier); status != http.StatusBadRequest {
		t.Fatalf("a code works once, second exchange = %d", status)
	}

	// A fresh code, exchanged properly.
	back = sendsTo(t, srv.URL+"/authorize", form)
	_, issued := exchange(back.Query().Get("code"), verifier)
	var tokens map[string]any
	_ = json.Unmarshal(issued, &tokens)
	_, keys := get(t, srv.URL+"/jwks")
	set, err := jwk.Parse(keys)
	if err != nil {
		t.Fatal(err)
	}
	id, err := jwt.Parse([]byte(tokens["id_token"].(string)), jwt.WithKeySet(set), jwt.WithAudience("studio"), jwt.WithIssuer(srv.URL))
	if err != nil {
		t.Fatalf("id token: %v", err)
	}
	if nonce, _ := id.Get("nonce"); nonce != "nn" || id.Subject() != Subject(reader.Email) {
		t.Fatalf("id token claims: nonce %v sub %s", nonce, id.Subject())
	}
	at, err := jwt.Parse([]byte(tokens["access_token"].(string)), jwt.WithKeySet(set), jwt.WithAudience("api"))
	if err != nil {
		t.Fatalf("access token: %v", err)
	}
	if amr, _ := at.Get("amr"); fmt.Sprint(amr) != "[pwd]" {
		t.Fatalf("amr without a second step = %v", amr)
	}
	if strings.Contains(string(page), "second step") {
		t.Fatal("a second step is offered without being asked for")
	}
	// Asked for a second step, it offers one and says it was used.
	q.Set("acr_values", "mfa")
	if _, page := get(t, srv.URL+"/authorize?"+q.Encode()); !strings.Contains(string(page), "Sign in with a second step") {
		t.Fatalf("authorize page = %s", page)
	}
	form.Set("decision", "second-step")
	_, issued = exchange(sendsTo(t, srv.URL+"/authorize", form).Query().Get("code"), verifier)
	var stepped map[string]string
	_ = json.Unmarshal(issued, &stepped)
	st, err := jwt.Parse([]byte(stepped["access_token"]), jwt.WithKeySet(set), jwt.WithAudience("api"))
	if err != nil {
		t.Fatalf("access token: %v", err)
	}
	if amr, _ := st.Get("amr"); fmt.Sprint(amr) != "[pwd otp]" {
		t.Fatalf("amr with a second step = %v", amr)
	}
	if email, _ := at.Get("email"); email != strings.ToLower(reader.Email) {
		t.Fatalf("access token email = %v", email)
	}
}

func TestProviderRefusals(t *testing.T) {
	p, _ := NewProvider("https://idp.test", "studio", "api", "https://studio.test/cb", "https://studio.test/login")
	h := p.Handler()
	do := func(method, target string, body url.Values) *httptest.ResponseRecorder {
		var rd io.Reader
		if body != nil {
			rd = strings.NewReader(body.Encode())
		}
		req := httptest.NewRequest(method, target, rd)
		if body != nil {
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := do(http.MethodGet, "/authorize?client_id=other", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("foreign client = %d", rec.Code)
	}
	rec := do(http.MethodPost, "/authorize", url.Values{"redirect_uri": {"https://studio.test/cb"}, "state": {"s"}, "decision": {"deny"}})
	if loc, _ := url.Parse(rec.Header().Get("Location")); loc.Query().Get("error") != "access_denied" {
		t.Fatalf("cancel redirect = %s", rec.Header().Get("Location"))
	}
	for _, other := range []string{"", "::", "https://elsewhere.test/cb", "https://studio.test/cb/more"} {
		if rec := do(http.MethodPost, "/authorize", url.Values{"redirect_uri": {other}, "decision": {"deny"}}); rec.Code != http.StatusBadRequest {
			t.Fatalf("unregistered redirect %q = %d", other, rec.Code)
		}
	}
	if rec := do(http.MethodGet, "/logout?post_logout_redirect_uri=https://elsewhere.test/", nil); rec.Code != http.StatusBadRequest {
		t.Fatalf("logout to an unregistered address = %d", rec.Code)
	}
	if rec := do(http.MethodPost, "/token", url.Values{"grant_type": {"password"}, "client_id": {"studio"}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("password grant = %d", rec.Code)
	}
	// An expired code is refused.
	_, challenge := pkce()
	p.codes["old"] = grant{redirect: "r", challenge: challenge, expires: time.Now().Add(-time.Second)}
	if rec := do(http.MethodPost, "/token", url.Values{"grant_type": {"authorization_code"}, "client_id": {"studio"}, "code": {"old"}, "redirect_uri": {"r"}}); rec.Code != http.StatusBadRequest {
		t.Fatalf("expired code = %d", rec.Code)
	}
	if rec := do(http.MethodGet, "/logout?post_logout_redirect_uri=https://studio.test/login", nil); rec.Header().Get("Location") != "https://studio.test/login" {
		t.Fatalf("logout = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do(http.MethodPost, "/logout", url.Values{"post_logout_redirect_uri": {"https://studio.test/login"}}); rec.Code != http.StatusFound ||
		rec.Header().Get("Location") != "https://studio.test/login" {
		t.Fatalf("logout from a server = %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do(http.MethodGet, "/logout", nil); rec.Code != http.StatusNoContent {
		t.Fatalf("logout without target = %d", rec.Code)
	}
}

type fakeDB struct {
	what, email string
	err         error
}

func (f *fakeDB) Age(_ context.Context, what, email string) (int64, error) {
	f.what, f.email = what, email
	return 2, f.err
}

func TestControlAges(t *testing.T) {
	db := &fakeDB{}
	h := (&Control{DB: db}).Handler()
	post := func(path, body string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, strings.NewReader(body)))
		return rec
	}
	rec := post("/control/age/links", `{"email":" `+strings.ToUpper(reader.Email)+` "}`)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"aged":2`) ||
		db.what != AgeLinks || db.email != strings.ToLower(reader.Email) {
		t.Fatalf("age links = %d %s; aged %q for %q", rec.Code, rec.Body, db.what, db.email)
	}
	if rec := post("/control/age/invitations", `{"email":"`+reader.Email+`"}`); rec.Code != http.StatusOK || db.what != AgeInvitations {
		t.Fatalf("age invitations = %d", rec.Code)
	}
	for _, bad := range []struct{ path, body string }{{"/control/age/people", `{"email":"x"}`}, {"/control/age/links", `{}`}, {"/control/age/links", `nope`}} {
		if rec := post(bad.path, bad.body); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s = %d", bad.path, bad.body, rec.Code)
		}
	}
	db.err = errors.New("down")
	if rec := post("/control/age/links", `{"email":"`+reader.Email+`"}`); rec.Code != http.StatusInternalServerError {
		t.Fatalf("db error = %d", rec.Code)
	}
}
