package accounts

import (
	"context"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
)

// The paths in Studio a mailed link opens. The token is in the fragment, so
// it never reaches a server log or a Referer header.
const (
	pathConfirm      = "/confirm"
	pathConfirmEmail = "/confirm-email"
	pathSignIn       = "/login/link"
	pathReset        = "/reset-password"
	pathInvite       = "/invite"
	pathAccount      = "/account"
)

// link is the address of a Studio page with token in its fragment.
func (s *Service) link(path, token string) string {
	return strings.TrimRight(s.cfg.EditorURL, "/") + path + "#" + token
}

// frame is the words around every mail, in one language.
type frame struct{ hello, questions string }

var (
	english = frame{"Hello,", "Questions: "}
	danish  = frame{"Hej,", "Spørgsmål: "}
)

// letter is a plain text mail in English: a greeting line, paragraphs, a link,
// and the installation's name at the end.
func (s *Service) letter(kind, to, subject string, paras ...string) mail.Message {
	return s.framed(english, kind, to, subject, paras...)
}

func (s *Service) framed(f frame, kind, to, subject string, paras ...string) mail.Message {
	var b strings.Builder
	b.WriteString(f.hello + "\n\n")
	for _, p := range paras {
		b.WriteString(p)
		b.WriteString("\n\n")
	}
	b.WriteString("— " + s.cfg.Installation + "\n")
	if s.cfg.Support != "" {
		b.WriteString(f.questions + s.cfg.Support + "\n")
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

func (s *Service) emailChangeMail(person uuid.UUID, to, token string) mail.Message {
	m := s.letter("email_change", to, "Confirm your new email address",
		"Open this link to make this your account's address. It works for 24 hours. "+
			"Until then your old address stays in use.",
		s.link(pathConfirmEmail, token),
		"If you did not ask for it, ignore this mail.")
	m.About = person
	return m
}

// checkMail is the operator's test mail.
func (s *Service) checkMail(to string) mail.Message {
	return s.letter("check", to, "Test mail",
		"This is a test. The administrator of this installation checked that it can send mail, and it can.",
		"Nothing is asked of you.")
}

// invitationMail is the mail that carries the link of invitation in.
func (s *Service) invitationMail(in orgs.Invitation, inviter, token string) mail.Message {
	org := in.OrgName
	if org == "" {
		org = "an organisation"
	}
	lead := "You are invited to join " + org + "."
	if inviter != "" {
		lead = inviter + " invited you to join " + org + "."
	}
	m := s.letter("invitation", in.Email, "Join "+org,
		lead,
		"Open this link to see the invitation and accept or decline it:",
		s.link(pathInvite, token),
		"The invitation is open until "+in.ExpiresAt.UTC().Format("2 January 2006")+".")
	m.About = in.ID
	return m
}

// mailKind is a notice about the second sign-in step: what happened, for the
// person to see that it was them.
type mailKind string

const (
	mailAppSetUp     mailKind = "app_set_up"
	mailAppReplaced  mailKind = "app_replaced"
	mailAppRemoved   mailKind = "app_removed"
	mailRecoveryNew  mailKind = "recovery_codes_new"
	mailRecoveryUsed mailKind = "recovery_code_used"
)

// notice is a subject and what it says.
type notice struct{ subject, text string }

var noticesEnglish = map[mailKind]notice{
	mailAppSetUp:     {"An app now gives your sign-in codes", "An app was set up for your account. Signing in now also asks for a code from it, and you are signed out everywhere else."},
	mailAppReplaced:  {"Your sign-in codes come from another app", "The app that gives your sign-in codes was replaced. The old app and the old recovery codes no longer work, and you are signed out everywhere else."},
	mailAppRemoved:   {"Signing in no longer asks for a code", "The app that gave your sign-in codes was removed, with its recovery codes. Signing in no longer asks for a code, and you are signed out everywhere else."},
	mailRecoveryNew:  {"You have new recovery codes", "New recovery codes were made for your account. The old ones no longer work."},
	mailRecoveryUsed: {"A recovery code was used", "One of your recovery codes was used in place of a code from your app. It does not work again."},
}

var noticesDanish = map[mailKind]notice{
	mailAppSetUp:     {"En app giver nu dine koder", "Der er sat en app op til din konto. Når du logger ind, skal du nu også bruge en kode fra den, og du er logget ud alle andre steder."},
	mailAppReplaced:  {"Dine koder kommer fra en anden app", "Den app, der giver dine koder, er skiftet ud. Den gamle app og de gamle gendannelseskoder virker ikke længere, og du er logget ud alle andre steder."},
	mailAppRemoved:   {"Du bliver ikke længere bedt om en kode", "Den app, der gav dine koder, er fjernet sammen med gendannelseskoderne. Du skal ikke længere bruge en kode for at logge ind, og du er logget ud alle andre steder."},
	mailRecoveryNew:  {"Du har fået nye gendannelseskoder", "Der er lavet nye gendannelseskoder til din konto. De gamle virker ikke længere."},
	mailRecoveryUsed: {"En gendannelseskode er brugt", "En af dine gendannelseskoder er brugt i stedet for en kode fra din app. Den virker ikke igen."},
}

func (s *Service) noticeMail(a Account, kind mailKind) mail.Message {
	f, n, was, not := english, noticesEnglish[kind], "If it was you, there is nothing to do.",
		"If it was not you, choose a new password at once and look at your account:"
	if a.Language == "da" {
		f, n, was, not = danish, noticesDanish[kind], "Var det dig, skal du ikke gøre noget.",
			"Var det ikke dig, så vælg straks en ny adgangskode, og se din konto efter:"
	}
	return s.framed(f, string(kind), a.Email, n.subject, n.text, was, not, strings.TrimRight(s.cfg.EditorURL, "/")+pathAccount)
}

// tell mails a notice about something that has happened already: a failure is
// logged and undoes nothing.
func (s *Service) tell(ctx context.Context, a Account, kind mailKind) {
	if !s.mailOn() {
		return
	}
	_ = s.send(ctx, s.noticeMail(a, kind)) // send logs what went wrong
}
