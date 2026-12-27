package app

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/accounts"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/secret"
)

// newAccountService wires Resotone's own accounts. outbox is where their mails
// wait, or nil without a mail server.
func newAccountService(cfg *config.Config, pool *pgxpool.Pool, orgStore *orgs.Store, sso bool, logger *slog.Logger) (svc *accounts.Service, outbox *mail.Outbox, err error) {
	a := cfg.Accounts
	store := accounts.NewPostgresStore(pool)
	deps := accounts.Deps{
		Store:   store,
		Limiter: store,
		Logger:  logger,
		Settings: accounts.Settings{
			Installation:         a.Installation,
			EditorURL:            a.EditorURL,
			Support:              a.SupportAddress,
			SelfRegistration:     a.SelfRegistration,
			SSO:                  sso,
			SSOName:              a.SSOName,
			OrganisationCreation: cfg.OrgCreation == orgs.CreationOpen,
			Limits:               a.Limits,
		},
	}
	if orgStore != nil {
		deps.Invitations, deps.Standing = orgStore, orgStore
	}
	if a.MailEnabled() {
		outbox = mail.NewOutbox(pool, nil)
		deps.Mail = outbox // set only here: a nil *Outbox must not become a non-nil Queue
	}
	if cfg.AppCodeKey != "" {
		if deps.AppCodes, err = secret.NewSealer(cfg.AppCodeKey, accounts.AppCodeKeyPurpose); err != nil {
			return nil, nil, fmt.Errorf("RESONANS_APP_CODE_KEY: %w", err)
		}
	}
	return accounts.New(deps), outbox, nil
}

// newAccounts is the accounts routes and, with a mail server, the mail worker.
// Without a database it returns nil: the routes answer 501. stop ends the
// worker and waits for it.
func newAccounts(ctx context.Context, cfg *config.Config, pool *pgxpool.Pool, orgStore *orgs.Store, sso bool, logger *slog.Logger) (api *accounts.API, stop func(), err error) {
	stop = func() {}
	if pool == nil {
		logger.Info("accounts_disabled", "detail", "no DATABASE_URL: Resotone's own accounts need the database")
		return nil, stop, nil
	}
	svc, outbox, err := newAccountService(cfg, pool, orgStore, sso, logger)
	if err != nil {
		return nil, stop, err
	}
	if err := svc.CheckAppCodeKey(ctx); err != nil {
		return nil, stop, err
	}
	stop = svc.Wait
	a := cfg.Accounts
	if outbox != nil {
		worker := &mail.Worker{Outbox: outbox, Sender: mail.NewSMTP(a.SMTP), Logger: logger, Every: a.MailPoll}
		wctx, cancel := context.WithCancel(ctx)
		done := make(chan struct{})
		go func() {
			defer close(done)
			worker.Run(wctx)
		}()
		stop = func() {
			svc.Wait()
			cancel()
			<-done
		}
		// Host, port and security only: never the user or the password.
		logger.Info("email_sending_on", "host", a.SMTP.Host, "port", a.SMTP.Port, "security", string(a.SMTP.Security))
	} else {
		logger.Warn("email_sending_off",
			"detail", "RESONANS_SMTP_HOST is not set: sign-in links, password reset, confirmation and invitation mails are off; self-registration is closed")
	}
	logger.Info("accounts_enabled", "selfRegistration", a.SelfRegistration && a.MailEnabled(), "sso", sso, "appCodes", cfg.AppCodeKey != "")
	return &accounts.API{Service: svc, Trusted: a.TrustedProxies, Logger: logger}, stop, nil
}
