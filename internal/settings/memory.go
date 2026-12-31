package settings

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// tenantSettings is one tenant's row.
type tenantSettings struct {
	enabledTypes []string
	previews     []PreviewAddress
	languages    LanguageChoice
	noFallback   bool // the zero row falls back
	documents    Documents
	media        MediaRules
	homePage     uuid.UUID
	approval     bool
	timeZone     string
}

// MemoryStore is the in-memory Store for dev/tests.
type MemoryStore struct {
	mu   sync.RWMutex
	rows map[uuid.UUID]tenantSettings
	log  *activity.MemoryStore // nil = changes write no entry
}

// NewMemoryStore returns an empty in-memory settings store.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{rows: map[uuid.UUID]tenantSettings{}}
}

var _ Store = (*MemoryStore)(nil)

func (m *MemoryStore) read(tenantID uuid.UUID) tenantSettings {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.rows[tenantID]
}

// change stores what set makes of the tenant's row, and writes the entry about
// it when differs says that it changed.
func (m *MemoryStore) change(ctx context.Context, tenantID uuid.UUID, about activity.Entry, differs func(was, now tenantSettings) bool, set func(*tenantSettings)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	was := m.rows[tenantID]
	now := was
	set(&now)
	m.rows[tenantID] = now
	if differs(was, now) {
		m.log.Record(ctx, about)
	}
	return nil
}

func (m *MemoryStore) EnabledTypes(_ context.Context, tenantID uuid.UUID) ([]string, error) {
	return slices.Clone(m.read(tenantID).enabledTypes), nil
}

func (m *MemoryStore) SetEnabledTypes(ctx context.Context, tenantID uuid.UUID, types []string) error {
	return m.change(ctx, tenantID, updated(tenantID, "", "enabledTypes"),
		func(was, now tenantSettings) bool { return !slices.Equal(was.enabledTypes, now.enabledTypes) },
		func(r *tenantSettings) { r.enabledTypes = slices.Clone(types) })
}

func (m *MemoryStore) PreviewAddresses(_ context.Context, tenantID uuid.UUID) ([]PreviewAddress, error) {
	return slices.Clone(m.read(tenantID).previews), nil
}

func (m *MemoryStore) SetPreviewAddresses(ctx context.Context, tenantID uuid.UUID, all []PreviewAddress) error {
	return m.change(ctx, tenantID, previewAddressesSet(tenantID, "", len(all)),
		func(was, now tenantSettings) bool { return !slices.Equal(was.previews, now.previews) },
		func(r *tenantSettings) { r.previews = slices.Clone(all) })
}

func (m *MemoryStore) LanguageChoice(_ context.Context, tenantID uuid.UUID) (LanguageChoice, error) {
	return m.read(tenantID).languageChoice(), nil
}

func (r tenantSettings) languageChoice() LanguageChoice {
	out := r.languages
	out.Locales, out.Fallback = slices.Clone(out.Locales), !r.noFallback
	return out
}

func (m *MemoryStore) SetLanguageChoice(ctx context.Context, tenantID uuid.UUID, c LanguageChoice) error {
	return m.change(ctx, tenantID, languagesChanged(tenantID, "", len(c.Locales)),
		func(was, now tenantSettings) bool { return !was.languageChoice().equal(now.languageChoice()) },
		func(r *tenantSettings) {
			c.Locales = slices.Clone(c.Locales)
			r.languages, r.noFallback = c, !c.Fallback
		})
}

func (m *MemoryStore) Documents(_ context.Context, tenantID uuid.UUID) (Documents, error) {
	return m.read(tenantID).documents, nil
}

func (m *MemoryStore) SetDocuments(ctx context.Context, tenantID uuid.UUID, d Documents) error {
	was := m.read(tenantID).documents
	var fields []string
	if was.DefaultType != d.DefaultType {
		fields = append(fields, "defaultType")
	}
	if was.SpecialSlugs != d.SpecialSlugs {
		fields = append(fields, "specialSlugs")
	}
	return m.change(ctx, tenantID, updated(tenantID, "", fields...),
		func(was, now tenantSettings) bool { return was.documents != now.documents },
		func(r *tenantSettings) { r.documents = d })
}

func (m *MemoryStore) MediaRules(_ context.Context, tenantID uuid.UUID) (MediaRules, error) {
	out := m.read(tenantID).media
	out.AllowedTypes = slices.Clone(out.AllowedTypes)
	return out, nil
}

func (m *MemoryStore) SetMediaRules(ctx context.Context, tenantID uuid.UUID, rules MediaRules) error {
	rules.AllowedTypes = slices.Clone(rules.AllowedTypes)
	return m.change(ctx, tenantID, mediaRulesChanged(tenantID, ""),
		func(was, now tenantSettings) bool { return !was.media.equal(now.media) },
		func(r *tenantSettings) { r.media = rules })
}

func (m *MemoryStore) HomePage(_ context.Context, tenantID uuid.UUID) (uuid.UUID, error) {
	return m.read(tenantID).homePage, nil
}

func (m *MemoryStore) SetHomePage(ctx context.Context, tenantID, document uuid.UUID) error {
	return m.change(ctx, tenantID, updated(tenantID, "", "homePage"),
		func(was, now tenantSettings) bool { return was.homePage != now.homePage },
		func(r *tenantSettings) { r.homePage = document })
}

func (m *MemoryStore) ApprovalRequired(_ context.Context, tenantID uuid.UUID) (bool, error) {
	return m.read(tenantID).approval, nil
}

func (m *MemoryStore) SetApprovalRequired(ctx context.Context, tenantID uuid.UUID, on bool) error {
	return m.change(ctx, tenantID, approvalRequiredSet(tenantID, "", on),
		func(was, now tenantSettings) bool { return was.approval != now.approval },
		func(r *tenantSettings) { r.approval = on })
}

func (m *MemoryStore) TimeZone(_ context.Context, tenantID uuid.UUID) (string, error) {
	return m.read(tenantID).timeZone, nil
}

func (m *MemoryStore) SetTimeZone(ctx context.Context, tenantID uuid.UUID, name string) error {
	return m.change(ctx, tenantID, updated(tenantID, "", "timeZone"),
		func(was, now tenantSettings) bool { return was.timeZone != now.timeZone },
		func(r *tenantSettings) { r.timeZone = name })
}
