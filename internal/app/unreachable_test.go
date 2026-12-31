package app

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/config"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/retention"
)

// A command whose database does not answer fails, and says that it was the
// connection.
func TestOneShotsFailWhenTheDatabaseDoesNotAnswer(t *testing.T) {
	t.Setenv("NODE_ENV", "development")
	t.Setenv("DATABASE_URL", "postgres://nobody@127.0.0.1:1/none?sslmode=disable&connect_timeout=1")
	t.Setenv("RESONANS_SEED_TENANT", uuid.NewString())
	ctx := context.Background()
	for name, run := range map[string]func() error{
		"seed":              func() error { return Seed(ctx) },
		"richtext-backfill": func() error { return RichTextBackfill(ctx, true) },
		"slug-audit":        func() error { return SlugAudit(ctx) },
		"migrate":           func() error { return Migrate(ctx) },
		"admin grant":       func() error { return AdminGrant(ctx, "https://id.example.org", "somebody", uuid.NewString()) },
	} {
		if err := run(); err == nil || !strings.Contains(err.Error(), "connect db") {
			t.Errorf("%s = %v, want the connection's error", name, err)
		}
	}
}

// Mail is there with a mail server only, and a key that cannot seal the codes
// from an app stops the start, naming its variable.
func TestAccountsFollowTheConfiguration(t *testing.T) {
	pool, err := pgxpool.New(context.Background(), "postgres://nobody@127.0.0.1:1/none")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	log := slog.New(slog.DiscardHandler)
	cfg := &config.Config{}
	svc, outbox, err := newAccountService(cfg, pool, orgs.NewStore(pool), false, log)
	if err != nil || svc == nil || outbox != nil {
		t.Errorf("without a mail server: %v, outbox %v, %v", svc, outbox, err)
	}
	cfg.Accounts.SMTP = mail.SMTPConfig{Host: "mail.example.org"}
	if _, outbox, err = newAccountService(cfg, pool, nil, false, log); err != nil || outbox == nil {
		t.Errorf("with a mail server: outbox %v, %v", outbox, err)
	}
	cfg.AppCodeKey = "too short"
	if _, _, err := newAccounts(context.Background(), cfg, pool, nil, false, log); err == nil || !strings.Contains(err.Error(), "RESONANS_APP_CODE_KEY") {
		t.Errorf("a bad key = %v", err)
	}
	if api, stop, err := newAccounts(context.Background(), cfg, nil, nil, false, log); api != nil || err != nil {
		t.Errorf("without a database: %v, %v", api, err)
	} else {
		stop()
	}
}

// Without a database no project is closed, and nothing is swept from the bin.
func TestWithoutADatabaseThereAreNoProjectsToAskAbout(t *testing.T) {
	if projectGate(nil) != nil {
		t.Error("a missing store became a gate")
	}
	if projectGate(&orgs.Store{}) == nil {
		t.Error("the store is not the gate")
	}
	s := binSweeper(&config.Config{BinRetentionDays: 30}, nil, content.NewMemoryStore(), media.NewMemoryStore(), slog.New(slog.DiscardHandler))
	if s != nil {
		t.Error("the bin is swept without a database")
	}
}

// Entries of Activity have their own period: they go when the bin keeps
// everything, and stay when only their own setting is 0.
func TestActivityIsCleanedWhateverTheBinKeeps(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	entries, memory := activityLog(nil)
	if memory == nil || entries != activity.Store(memory) {
		t.Fatal("without a database the memory stores and the clean-up have different entries")
	}
	c := activityCleaner(&config.Config{BinRetentionDays: 0, ActivityRetentionDays: 90}, entries, log)
	if c == nil || c.Period != 90*24*time.Hour || c.Entries != retention.Entries(memory) {
		t.Errorf("cleaner = %+v", c)
	}
	if c := activityCleaner(&config.Config{BinRetentionDays: 30, ActivityRetentionDays: 0}, entries, log); c != nil {
		t.Errorf("0 days = %+v, want no cleaner", c)
	}
}
