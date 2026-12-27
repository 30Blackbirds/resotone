package mail

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"
)

// cert is a self-signed certificate for 127.0.0.1 and a pool that trusts it.
func cert(t *testing.T) (tls.Certificate, *x509.CertPool) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "mail.test"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		DNSNames: []string{"mail.test"}, KeyUsage: x509.KeyUsageDigitalSignature,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := x509.ParseCertificate(der)
	pool := x509.NewCertPool()
	pool.AddCert(c)
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}, pool
}

// server is a minimal SMTP server: enough of RFC 5321 for one message.
type server struct {
	t        *testing.T
	ln       net.Listener
	tls      *tls.Config
	pool     *x509.CertPool // trusts this server's certificate
	starttls bool           // offer STARTTLS
	implicit bool           // TLS from the first byte
	mu       sync.Mutex
	got      []string // DATA of every message
	auth     []string
	authCode int // answer to AUTH; 235 when 0
	rcptCode int // answer to RCPT; 250 when 0
	dataCode int // answer after DATA; 250 when 0
}

func newServer(t *testing.T, configure func(*server)) *server {
	t.Helper()
	c, pool := cert(t)
	s := &server{t: t, pool: pool, tls: &tls.Config{Certificates: []tls.Certificate{c}, MinVersion: tls.VersionTLS12}}
	if configure != nil {
		configure(s)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s.ln = ln
	t.Cleanup(func() { _ = ln.Close() })
	go s.serve()
	return s
}

func (s *server) port() int { return s.ln.Addr().(*net.TCPAddr).Port }

func (s *server) serve() {
	for {
		conn, err := s.ln.Accept()
		if err != nil {
			return
		}
		go s.session(conn)
	}
}

func (s *server) session(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	if s.implicit {
		conn = tls.Server(conn, s.tls)
	}
	tp := textproto.NewConn(conn)
	secure := s.implicit
	_ = tp.PrintfLine("220 mail.test ESMTP")
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		cmd := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		switch cmd {
		case "EHLO", "HELO":
			if s.starttls && !secure {
				_ = tp.PrintfLine("250-mail.test")
				_ = tp.PrintfLine("250-STARTTLS")
				_ = tp.PrintfLine("250 AUTH PLAIN")
			} else {
				_ = tp.PrintfLine("250-mail.test")
				_ = tp.PrintfLine("250 AUTH PLAIN")
			}
		case "STARTTLS":
			_ = tp.PrintfLine("220 go ahead")
			tc := tls.Server(conn, s.tls)
			if err := tc.Handshake(); err != nil {
				return
			}
			conn, secure = tc, true
			tp = textproto.NewConn(conn)
		case "AUTH":
			s.mu.Lock()
			s.auth = append(s.auth, line)
			s.mu.Unlock()
			code := s.authCode
			if code == 0 {
				code = 235
			}
			_ = tp.PrintfLine("%d auth", code)
		case "MAIL":
			_ = tp.PrintfLine("250 ok")
		case "RCPT":
			code := s.rcptCode
			if code == 0 {
				code = 250
			}
			_ = tp.PrintfLine("%d rcpt", code)
		case "DATA":
			_ = tp.PrintfLine("354 go")
			r := bufio.NewReader(tp.DotReader())
			var b strings.Builder
			_, _ = r.WriteTo(&b)
			s.mu.Lock()
			s.got = append(s.got, b.String())
			s.mu.Unlock()
			code := s.dataCode
			if code == 0 {
				code = 250
			}
			_ = tp.PrintfLine("%d queued", code)
		case "QUIT":
			_ = tp.PrintfLine("221 bye")
			return
		default:
			_ = tp.PrintfLine("502 no")
		}
	}
}

func (s *server) messages() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.got...)
}

var msg = Message{Kind: "confirm", To: majaPerson.Email, Subject: "Bekræft din adresse", Body: "Hej,\n\nÅbn linket: https://studio.example.test/confirm#abc\n"}

const smtpPassword = "a-test-mail-password"

// sender sends to s and trusts pool (s's own certificate when pool is nil).
func sender(s *server, sec Security, user string, pool ...*x509.CertPool) *SMTP {
	trust := s.pool
	if len(pool) > 0 {
		trust = pool[0]
	}
	m := NewSMTP(SMTPConfig{Host: "127.0.0.1", Port: s.port(), Security: sec, User: user, Password: smtpPassword, From: studioPerson.Email, FromName: "Studio", Timeout: 5 * time.Second})
	m.tlsConfig = &tls.Config{ServerName: "mail.test", RootCAs: trust, MinVersion: tls.VersionTLS12}
	return m
}

func TestSendStartTLS(t *testing.T) {
	s := newServer(t, func(s *server) { s.starttls = true })
	m := sender(s, StartTLS, "user")
	if err := m.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	got := s.messages()
	if len(got) != 1 {
		t.Fatalf("got %d messages", len(got))
	}
	for _, want := range []string{"From: \"Studio\" <" + studioPerson.Email + ">", "To: " + majaPerson.Email, "Subject: =?utf-8?q?", "Content-Type: text/plain; charset=utf-8", "Auto-Submitted: auto-generated", "confirm#abc"} {
		if !strings.Contains(got[0], want) {
			t.Errorf("message lacks %q:\n%s", want, got[0])
		}
	}
	if len(s.auth) != 1 || !strings.HasPrefix(s.auth[0], "AUTH PLAIN") {
		t.Errorf("auth = %v", s.auth)
	}
}

func TestSendImplicitTLSAndPlain(t *testing.T) {
	s := newServer(t, func(s *server) { s.implicit = true })
	m := sender(s, TLS, "")
	if err := m.Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	plain := newServer(t, nil)
	if err := sender(plain, None, "").Send(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if len(plain.messages()) != 1 {
		t.Error("plain server got nothing")
	}
}

func TestSendRefusals(t *testing.T) {
	ctx := context.Background()
	// No STARTTLS on offer: nothing is sent.
	noTLS := newServer(t, nil)
	if err := sender(noTLS, StartTLS, "").Send(ctx, msg); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("without STARTTLS = %v", err)
	}
	// A password never goes over plain text.
	if err := sender(noTLS, None, "user").Send(ctx, msg); !errors.Is(err, ErrPermanent) {
		t.Errorf("password in plain = %v", err)
	}
	// A refused password is named by its step and its code, and never shown
	// (US-R380 AC-4).
	wrong := newServer(t, func(s *server) { s.starttls, s.authCode = true, 535 })
	if err := sender(wrong, StartTLS, "user").Send(ctx, msg); err == nil || !strings.Contains(err.Error(), "auth: 535") || strings.Contains(err.Error(), smtpPassword) {
		t.Errorf("a wrong password = %v", err)
	}
	// The wrong certificate fails the handshake.
	bad := newServer(t, func(s *server) { s.implicit = true })
	_, other := cert(t)
	if err := sender(bad, TLS, "", other).Send(ctx, msg); err == nil {
		t.Error("an untrusted certificate was accepted")
	}
	// 5xx is permanent, 4xx is not.
	reject := newServer(t, func(s *server) { s.rcptCode = 550 })
	if err := sender(reject, None, "").Send(ctx, msg); !errors.Is(err, ErrPermanent) {
		t.Errorf("550 = %v", err)
	}
	later := newServer(t, func(s *server) { s.dataCode = 451 })
	if err := sender(later, None, "").Send(ctx, msg); err == nil || errors.Is(err, ErrPermanent) {
		t.Errorf("451 = %v", err)
	}
	// Nobody listening.
	m := NewSMTP(SMTPConfig{Host: "127.0.0.1", Port: 1, Security: None, From: senderPerson.Email, Timeout: time.Second})
	if err := m.Send(ctx, msg); err == nil || errors.Is(err, ErrPermanent) {
		t.Errorf("no server = %v", err)
	}
	// An invalid message is never sent.
	if err := m.Send(ctx, Message{Kind: "x", To: aPerson.Email, Subject: "s"}); !errors.Is(err, ErrPermanent) {
		t.Errorf("invalid message = %v", err)
	}
}

func TestValid(t *testing.T) {
	if err := msg.Valid(); err != nil {
		t.Fatal(err)
	}
	for name, m := range map[string]Message{
		"kind":      {To: aPerson.Email, Subject: "s", Body: "b"},
		"to":        {Kind: "k", To: "A <" + aPerson.Email + ">", Subject: "s", Body: "b"},
		"two to":    {Kind: "k", To: aPerson.Email + ", c@d.example", Subject: "s", Body: "b"},
		"subject":   {Kind: "k", To: aPerson.Email, Subject: "s\r\nBcc: x@y.example", Body: "b"},
		"no body":   {Kind: "k", To: aPerson.Email, Subject: "s"},
		"empty sub": {Kind: "k", To: aPerson.Email, Body: "b"},
	} {
		if m.Valid() == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestParseSecurity(t *testing.T) {
	for in, want := range map[string]Security{"": StartTLS, "STARTTLS": StartTLS, " tls ": TLS, "none": None} {
		if got, ok := ParseSecurity(in); !ok || got != want {
			t.Errorf("ParseSecurity(%q) = %s, %v", in, got, ok)
		}
	}
	if _, ok := ParseSecurity("ssl"); ok {
		t.Error("ssl accepted")
	}
}

func TestPlainAuth(t *testing.T) {
	a := plainAuth{user: "u", password: "p"}
	proto, resp, err := a.Start(nil)
	if proto != "PLAIN" || string(resp) != "\x00u\x00p" || err != nil {
		t.Errorf("start = %s %q %v", proto, resp, err)
	}
	if _, err := a.Next(nil, true); err == nil {
		t.Error("a challenge was answered")
	}
	if b, err := a.Next(nil, false); b != nil || err != nil {
		t.Errorf("next = %q, %v", b, err)
	}
	if got := quotedPrintable("a\r\nb=c"); got != "a\r\nb=3Dc" {
		t.Errorf("quoted-printable = %q", got)
	}
}
