package accounts

import (
	"strings"
	"time"

	"github.com/30blackbirds/resotone/internal/mail"
)

// The paths in Studio a mailed link opens. The token is in the fragment, so
// it never reaches a server log or a Referer header.
const (
	pathConfirm      = "/confirm"
	pathConfirmEmail = "/confirm-email"
	pathSignIn       = "/login/link"
	pathReset        = "/reset-password"
	pathInvite       = "/invite"
)

// link is the address of a Studio page with token in its fragment.
func (s *Service) link(path, token string) string {
	return strings.TrimRight(s.cfg.EditorURL, "/") + path + "#" + token
}

// letter is a plain text mail: a greeting line, paragraphs, a link, and the
// installation's name at the end.
func (s *Service) letter(kind, to, subject string, paras ...string) mail.Message {
	var b strings.Builder
	b.WriteString("Hello,\n\n")
	for _, p := range paras {
		b.WriteString(p)
		b.WriteString("\n\n")
	}
	b.WriteString("— " + s.cfg.Installation + "\n")
	if s.cfg.Support != "" {
		b.WriteString("Questions: " + s.cfg.Support + "\n")
	}
	return mail.Message{Kind: kind, To: to, Subject: subject + " – " + s.cfg.Installation, Body: b.String()}
}

func (s *Service) confirmMail(to, token string) mail.Message {
	return s.letter("confirm", to, "Confirm your email address",
		"Open this link to confirm your address and choose your password. It works for 24 hours.",
		s.link(pathConfirm, token),
		"If you did not create an account, ignore this mail.")
}

func (s *Service) alreadyMail(to string) mail.Message {
	return s.letter("already_registered", to, "You already have an account",
		"Someone tried to create an account with this address, but it already has one. "+
			"Sign in, or choose \"Forgot password\" if you do not remember your password:",
		strings.TrimRight(s.cfg.EditorURL, "/")+"/login",
		"If it was not you, ignore this mail. Nothing was changed.")
}

func (s *Service) signInMail(to, token string) mail.Message {
	return s.letter("sign_in", to, "Your sign-in link",
		"Open this link to sign in. It works once, for 15 minutes.",
		s.link(pathSignIn, token),
		"If you did not ask for it, ignore this mail.")
}

func (s *Service) resetMail(to, token string) mail.Message {
	return s.letter("reset", to, "Choose a new password",
		"Open this link to choose a new password. It works once, for 1 hour. "+
			"Choosing a new password signs you out everywhere else.",
		s.link(pathReset, token),
		"If you did not ask for it, ignore this mail; your password stays as it is.")
}

func (s *Service) emailChangeMail(to, token string) mail.Message {
	return s.letter("email_change", to, "Confirm your new email address",
		"Open this link to make this your account's address. It works for 24 hours. "+
			"Until then your old address stays in use.",
		s.link(pathConfirmEmail, token),
		"If you did not ask for it, ignore this mail.")
}

// invitationMail is the mail that carries an invitation link.
func (s *Service) invitationMail(to, inviter, org, token string, expires time.Time) mail.Message {
	lead := "You are invited to join " + org + "."
	if inviter != "" {
		lead = inviter + " invited you to join " + org + "."
	}
	return s.letter("invitation", to, "Join "+org,
		lead,
		"Open this link to see the invitation and accept or decline it:",
		s.link(pathInvite, token),
		"The invitation is open until "+expires.UTC().Format("2 January 2006")+".")
}
