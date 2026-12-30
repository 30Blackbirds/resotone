package settings

import (
	"context"
	"slices"
	"sync"

	"github.com/google/uuid"
)

// tenantSettings is one tenant's row.
type tenantSettings struct {
	enabledTypes []string
	previews     []PreviewAddress
	locales      []string
	homePage     uuid.UUID
	approval     bool
	timeZone     string
}

// MemoryStore is the in-memory Store for dev/tests.
type MemoryStore struct {
	mu   sync.RWMutex
	rows map[uuid.UUID]tenantSettings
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

func (m *MemoryStore) change(tenantID uuid.UUID, set func(*tenantSettings)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	row := m.rows[tenantID]
	set(&row)
	m.rows[tenantID] = row
	return nil
}

func (m *MemoryStore) EnabledTypes(_ context.Context, tenantID uuid.UUID) ([]string, error) {
	return slices.Clone(m.read(tenantID).enabledTypes), nil
}

func (m *MemoryStore) SetEnabledTypes(_ context.Context, tenantID uuid.UUID, types []string) error {
	return m.change(tenantID, func(r *tenantSettings) { r.enabledTypes = slices.Clone(types) })
}

func (m *MemoryStore) PreviewAddresses(_ context.Context, tenantID uuid.UUID) ([]PreviewAddress, error) {
	return slices.Clone(m.read(tenantID).previews), nil
}

func (m *MemoryStore) SetPreviewAddresses(_ context.Context, tenantID uuid.UUID, all []PreviewAddress) error {
	return m.change(tenantID, func(r *tenantSettings) { r.previews = slices.Clone(all) })
}

func (m *MemoryStore) Locales(_ context.Context, tenantID uuid.UUID) ([]string, error) {
	return slices.Clone(m.read(tenantID).locales), nil
}

func (m *MemoryStore) SetLocales(_ context.Context, tenantID uuid.UUID, locales []string) error {
	return m.change(tenantID, func(r *tenantSettings) { r.locales = slices.Clone(locales) })
}

func (m *MemoryStore) HomePage(_ context.Context, tenantID uuid.UUID) (uuid.UUID, error) {
	return m.read(tenantID).homePage, nil
}

func (m *MemoryStore) SetHomePage(_ context.Context, tenantID, document uuid.UUID) error {
	return m.change(tenantID, func(r *tenantSettings) { r.homePage = document })
}

func (m *MemoryStore) ApprovalRequired(_ context.Context, tenantID uuid.UUID) (bool, error) {
	return m.read(tenantID).approval, nil
}

func (m *MemoryStore) SetApprovalRequired(_ context.Context, tenantID uuid.UUID, on bool) error {
	return m.change(tenantID, func(r *tenantSettings) { r.approval = on })
}

func (m *MemoryStore) TimeZone(_ context.Context, tenantID uuid.UUID) (string, error) {
	return m.read(tenantID).timeZone, nil
}

func (m *MemoryStore) SetTimeZone(_ context.Context, tenantID uuid.UUID, name string) error {
	return m.change(tenantID, func(r *tenantSettings) { r.timeZone = name })
}
