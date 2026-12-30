package media

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/settings"
)

// What a project chose is what holds, never past the installation's own limit;
// a project that chose nothing keeps the 25 MB it always had (US-R314).
func TestRulesOfAProject(t *testing.T) {
	const mb = 1 << 20
	png := []string{"image/png"}
	for name, tt := range map[string]struct {
		chosen Rules
		limit  int64
		want   Rules
	}{
		"nothing chosen":           {Rules{}, 50 * mb, Rules{MaxBytes: 25 * mb, AllowedTypes: AllowedTypes()}},
		"nothing chosen, low":      {Rules{}, 10 * mb, Rules{MaxBytes: 10 * mb, AllowedTypes: AllowedTypes()}},
		"a new project":            {Rules(settings.NewProjectMediaRules()), 50 * mb, Rules{MaxBytes: 50 * mb, AllowedTypes: AllowedTypes(), RequireAlt: true}},
		"its own":                  {Rules{MaxBytes: 5 * mb, AllowedTypes: png}, 50 * mb, Rules{MaxBytes: 5 * mb, AllowedTypes: png}},
		"the limit went down":      {Rules{MaxBytes: 40 * mb}, 30 * mb, Rules{MaxBytes: 30 * mb, AllowedTypes: AllowedTypes()}},
		"a type no longer allowed": {Rules{MaxBytes: mb, AllowedTypes: []string{"image/png", "image/svg+xml"}}, 50 * mb, Rules{MaxBytes: mb, AllowedTypes: png}},
	} {
		svc := NewService(NewMemoryStore(), NewMemoryBackend(), NewURLBuilder("https://cdn.test"), WithRules(StaticRules(tt.chosen)), WithMaxBytes(tt.limit))
		if got, err := svc.Rules(context.Background(), tenantA); err != nil || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: %+v, %v; want %+v", name, got, err, tt.want)
		}
	}
}

func TestCheckRules(t *testing.T) {
	svc := NewService(NewMemoryStore(), NewMemoryBackend(), NewURLBuilder("https://cdn.test"), WithMaxBytes(100))
	got, err := svc.CheckRules(Rules{MaxBytes: 100, AllowedTypes: []string{"image/webp", "image/png", "image/webp"}, RequireAlt: true})
	if want := (Rules{MaxBytes: 100, AllowedTypes: []string{"image/png", "image/webp"}, RequireAlt: true}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("CheckRules = %+v, %v; want %+v", got, err, want)
	}
	for name, bad := range map[string]Rules{
		"no size":        {AllowedTypes: []string{"image/png"}},
		"past the limit": {MaxBytes: 101, AllowedTypes: []string{"image/png"}},
		"no type":        {MaxBytes: 1},
		"SVG":            {MaxBytes: 1, AllowedTypes: []string{"image/png", "image/svg+xml"}},
	} {
		if _, err := svc.CheckRules(bad); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

func TestChosenRulesComeFromTheSettings(t *testing.T) {
	ctx, project := context.Background(), uuid.New()
	conf := settings.NewMemoryStore()
	svc := NewService(NewMemoryStore(), NewMemoryBackend(), NewURLBuilder("https://cdn.test"), WithRules(ChosenRules{Store: conf}))
	if err := conf.SetMediaRules(ctx, project, settings.MediaRules{MaxBytes: 7, RequireAlt: true}); err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Rules(ctx, project); err != nil || got.MaxBytes != 7 || !got.RequireAlt {
		t.Errorf("Rules = %+v, %v", got, err)
	}
}
