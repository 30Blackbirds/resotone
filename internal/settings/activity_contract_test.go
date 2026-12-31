package settings

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/activity/activitytest"
	"github.com/30blackbirds/resotone/internal/auth"
)

func TestMemoryActivity(t *testing.T) {
	log := activity.NewMemoryStore()
	s := NewMemoryStore()
	s.SetActivity(log)
	runActivityContract(t, s, uuid.New(), "", log.Rows)
}

// runActivityContract is what both stores write in Activity (US-R341): one
// entry for each setting that was changed, and none when it was that already.
// name is what the store calls the project, with the space before it.
func runActivityContract(t *testing.T, s Store, project uuid.UUID, name string, rows func(uuid.UUID) []activity.Row) {
	t.Helper()
	person := uuid.New()
	ctx := auth.WithActor(context.Background(), auth.Actor{Sub: "s", UserID: person})
	watch := activitytest.Watch{Rows: rows, By: activity.Actor{Kind: activity.ByPerson, Person: person}}
	for _, c := range settingChanges(ctx, s, project) {
		for again, want := range [][]string{{c.action + name + c.details}, nil} {
			if err := c.make(); err != nil {
				t.Fatalf("%s: %v", c.what, err)
			}
			watch.Expect(t, c.what+map[int]string{1: ", again"}[again], project, want...)
		}
	}
	for what, same := range map[string]func() error{
		"no home page":        func() error { return s.SetHomePage(ctx, uuid.New(), uuid.Nil) },
		"no preview address":  func() error { return s.SetPreviewAddresses(ctx, project, nil) },
		"no choice of a type": func() error { return s.SetEnabledTypes(ctx, project, nil) },
	} {
		if err := same(); err != nil {
			t.Fatal(err)
		}
		if what == "no home page" {
			watch.Expect(t, what, project)
		} else if n := len(watch.New(project)); n != 1 {
			t.Errorf("%s: %d entries, want 1", what, n)
		}
	}
}

type settingChange struct {
	what, action, details string
	make                  func() error
}

// settingChanges is a change to each setting, all from their first values.
func settingChanges(ctx context.Context, s Store, project uuid.UUID) []settingChange {
	return []settingChange{
		{"types", "project.updated", ` {"fields":["enabledTypes"]}`, func() error { return s.SetEnabledTypes(ctx, project, []string{"page"}) }},
		{"addresses", "project.preview_addresses_set", ` {"count":2}`, func() error {
			return s.SetPreviewAddresses(ctx, project, []PreviewAddress{{Name: "Production", URL: "https://a.test"}, {Name: "Test", URL: "https://b.test"}})
		}},
		{"languages", "project.languages_changed", ` {"count":2}`, func() error {
			return s.SetLanguageChoice(ctx, project, LanguageChoice{Locales: []string{"da", "en"}, Default: "da", Fallback: true})
		}},
		{"fallback", "project.languages_changed", ` {"count":2}`, func() error {
			return s.SetLanguageChoice(ctx, project, LanguageChoice{Locales: []string{"da", "en"}, Default: "da"})
		}},
		{"documents", "project.updated", ` {"fields":["defaultType","specialSlugs"]}`, func() error {
			return s.SetDocuments(ctx, project, Documents{DefaultType: "page", SpecialSlugs: true})
		}},
		{"default type", "project.updated", ` {"fields":["defaultType"]}`, func() error {
			return s.SetDocuments(ctx, project, Documents{DefaultType: "post", SpecialSlugs: true})
		}},
		{"media rules", "project.media_rules_changed", ``, func() error {
			return s.SetMediaRules(ctx, project, MediaRules{MaxBytes: 5, AllowedTypes: []string{"image/png"}})
		}},
		{"home page", "project.updated", ` {"fields":["homePage"]}`, func() error { return s.SetHomePage(ctx, project, project) }},
		{"approval", "project.approval_required_set", ` {"required":true}`, func() error { return s.SetApprovalRequired(ctx, project, true) }},
		{"time zone", "project.updated", ` {"fields":["timeZone"]}`, func() error { return s.SetTimeZone(ctx, project, "Europe/Copenhagen") }},
	}
}
