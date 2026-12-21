package e2efake

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/textproto"
	"strings"
	"time"
)

// SMTPSink receives mail over plain SMTP and puts it in a mailbox. It speaks
// the part of RFC 5321 a submitting client needs (EHLO, MAIL, RCPT, DATA,
// RSET, NOOP, QUIT) and offers no extension, so a client configured for
// STARTTLS refuses it: the stack sets RESONANS_SMTP_SECURITY=none.
type SMTPSink struct {
	Box    *Mailbox
	Logger *slog.Logger
}

// Serve accepts connections until the listener is closed or ctx ends.
func (s *SMTPSink) Serve(ctx context.Context, l net.Listener) error {
	go func() {
		<-ctx.Done()
		_ = l.Close()
	}()
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		go s.session(c)
	}
}

func (s *SMTPSink) session(c net.Conn) {
	defer func() { _ = c.Close() }()
	_ = c.SetDeadline(time.Now().Add(time.Minute))
	tp := textproto.NewConn(c)
	reply := func(code int, msg string) bool { return tp.PrintfLine("%d %s", code, msg) == nil }
	if !reply(220, "resotone-e2efake ready") {
		return
	}
	var rcpt []string
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		verb, arg, _ := strings.Cut(line, " ")
		switch strings.ToUpper(verb) {
		case "EHLO", "HELO":
			reply(250, "resotone-e2efake")
		case "MAIL":
			rcpt = nil
			reply(250, "ok")
		case "RCPT":
			addr, ok := angle(arg)
			if !ok {
				reply(501, "RCPT TO:<address>")
				continue
			}
			rcpt = append(rcpt, addr)
			reply(250, "ok")
		case "DATA":
			if len(rcpt) == 0 {
				reply(503, "RCPT first")
				continue
			}
			reply(354, "end with <CRLF>.<CRLF>")
			raw, err := tp.ReadDotBytes()
			if err != nil {
				return
			}
			if err := s.store(rcpt, raw); err != nil {
				s.Logger.Warn("e2efake_mail_unreadable", "err", err)
				reply(554, "unreadable message")
				continue
			}
			rcpt = nil
			reply(250, "stored")
		case "RSET":
			rcpt = nil
			reply(250, "ok")
		case "NOOP":
			reply(250, "ok")
		case "QUIT":
			reply(221, "bye")
			return
		default:
			reply(502, "not implemented")
		}
	}
}

// angle reads the address out of "TO:<a@b>".
func angle(arg string) (string, bool) {
	i, j := strings.Index(arg, "<"), strings.LastIndex(arg, ">")
	if i < 0 || j <= i+1 {
		return "", false
	}
	return arg[i+1 : j], true
}

// store decodes one message (headers, an encoded subject, a quoted-printable
// body) and files it once per recipient.
func (s *SMTPSink) store(rcpt []string, raw []byte) error {
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		return err
	}
	subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if err != nil {
		return err
	}
	body := msg.Body
	if strings.EqualFold(msg.Header.Get("Content-Transfer-Encoding"), "quoted-printable") {
		body = quotedprintable.NewReader(body)
	}
	text, err := io.ReadAll(bufio.NewReader(body))
	if err != nil {
		return err
	}
	clean := strings.ReplaceAll(string(text), "\r\n", "\n")
	for _, to := range rcpt {
		s.Box.Add(to, subject, clean)
	}
	return nil
}
