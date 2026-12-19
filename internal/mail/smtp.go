package mail

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// Security is how the connection to the mail server is protected.
type Security string

const (
	// StartTLS connects in plain text and upgrades with STARTTLS before
	// anything is sent; a server that does not offer it is an error.
	StartTLS Security = "starttls"
	// TLS connects with TLS from the first byte (port 465).
	TLS Security = "tls"
	// None sends in plain text. Only for a mail server on the same host or
	// private network; refused in production by the configuration.
	None Security = "none"
)

// ParseSecurity reads a Security; "" is StartTLS.
func ParseSecurity(s string) (Security, bool) {
	switch Security(strings.ToLower(strings.TrimSpace(s))) {
	case "", StartTLS:
		return StartTLS, true
	case TLS:
		return TLS, true
	case None:
		return None, true
	}
	return "", false
}

// SMTPConfig is the mail server and the sender.
type SMTPConfig struct {
	Host     string
	Port     int
	Security Security
	// User and Password authenticate with PLAIN, over a protected connection
	// only. Empty User sends without authenticating.
	User     string
	Password string
	// From is the sender's address and FromName the name shown with it.
	From     string
	FromName string
	// Timeout bounds one delivery, connection included. 0 is 30 seconds.
	Timeout time.Duration
}

// SMTP sends over one connection per message.
type SMTP struct {
	cfg SMTPConfig
	// dial is net.Dialer.DialContext; tests replace it.
	dial func(ctx context.Context, network, addr string) (net.Conn, error)
	// tlsConfig is the client TLS configuration; tests replace it.
	tlsConfig *tls.Config
}

// NewSMTP returns a sender for cfg.
func NewSMTP(cfg SMTPConfig) *SMTP {
	if cfg.Timeout == 0 {
		cfg.Timeout = 30 * time.Second
	}
	return &SMTP{
		cfg:       cfg,
		dial:      (&net.Dialer{}).DialContext,
		tlsConfig: &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12},
	}
}

// Send delivers m. A 5xx answer is ErrPermanent.
func (s *SMTP) Send(ctx context.Context, m Message) error {
	if err := m.Valid(); err != nil {
		return fmt.Errorf("%w: %w", ErrPermanent, err)
	}
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	addr := net.JoinHostPort(s.cfg.Host, strconv.Itoa(s.cfg.Port))
	conn, err := s.dial(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("mail: connect: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	if s.cfg.Security == TLS {
		tc := tls.Client(conn, s.tlsConfig)
		if err := tc.HandshakeContext(ctx); err != nil {
			_ = conn.Close()
			return fmt.Errorf("mail: tls: %w", err)
		}
		conn = tc
	}
	c, err := smtp.NewClient(conn, s.cfg.Host)
	if err != nil {
		_ = conn.Close()
		return classify("greeting", err)
	}
	defer func() { _ = c.Close() }()
	if s.cfg.Security == StartTLS {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return fmt.Errorf("mail: the server does not offer STARTTLS")
		}
		if err := c.StartTLS(s.tlsConfig); err != nil {
			return classify("starttls", err)
		}
	}
	if s.cfg.User != "" {
		if s.cfg.Security == None {
			return fmt.Errorf("%w: mail: will not send a password over an unprotected connection", ErrPermanent)
		}
		if err := c.Auth(plainAuth{user: s.cfg.User, password: s.cfg.Password}); err != nil {
			return classify("auth", err)
		}
	}
	if err := c.Mail(s.cfg.From); err != nil {
		return classify("mail from", err)
	}
	if err := c.Rcpt(m.To); err != nil {
		return classify("rcpt", err)
	}
	w, err := c.Data()
	if err != nil {
		return classify("data", err)
	}
	if _, err := w.Write(s.render(m, time.Now())); err != nil {
		return classify("data", err)
	}
	if err := w.Close(); err != nil {
		return classify("data", err)
	}
	return classify("quit", c.Quit())
}

// render is the message as sent: headers and a plain text body in UTF-8,
// quoted-printable, with CRLF line ends.
func (s *SMTP) render(m Message, now time.Time) []byte {
	from := (&mail.Address{Name: s.cfg.FromName, Address: s.cfg.From}).String()
	var id [12]byte
	_, _ = rand.Read(id[:])
	domain := s.cfg.From[strings.LastIndex(s.cfg.From, "@")+1:]
	var b strings.Builder
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", from)
	h("To", m.To)
	h("Subject", mime.QEncoding.Encode("utf-8", m.Subject))
	h("Date", now.UTC().Format(time.RFC1123Z))
	h("Message-ID", "<"+hex.EncodeToString(id[:])+"@"+domain+">")
	h("MIME-Version", "1.0")
	h("Content-Type", "text/plain; charset=utf-8")
	h("Content-Transfer-Encoding", "quoted-printable")
	h("Auto-Submitted", "auto-generated")
	b.WriteString("\r\n")
	b.WriteString(quotedPrintable(m.Body))
	return []byte(b.String())
}

// classify wraps an SMTP error, marking 5xx answers permanent.
func classify(step string, err error) error {
	if err == nil {
		return nil
	}
	var te *textproto.Error
	if errors.As(err, &te) && te.Code >= 500 {
		return fmt.Errorf("%w: mail: %s: %d", ErrPermanent, step, te.Code)
	}
	if errors.As(err, &te) {
		return fmt.Errorf("mail: %s: %d", step, te.Code)
	}
	return fmt.Errorf("mail: %s: %w", step, err)
}

// plainAuth is PLAIN. net/smtp's PlainAuth refuses any host but localhost
// without TLS, which is the right rule but checks the host name; Send already
// refuses a password on an unprotected connection itself.
type plainAuth struct{ user, password string }

func (a plainAuth) Start(*smtp.ServerInfo) (string, []byte, error) {
	return "PLAIN", []byte("\x00" + a.user + "\x00" + a.password), nil
}

func (a plainAuth) Next(_ []byte, more bool) ([]byte, error) {
	if more {
		return nil, errors.New("mail: unexpected server challenge")
	}
	return nil, nil
}
