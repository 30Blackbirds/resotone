package activity

import (
	"time"

	"github.com/google/uuid"
)

// Age moves the entries of place back in time, for the contract tests.
func (m *MemoryStore) Age(place uuid.UUID, d time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for i := range m.rows {
		if m.rows[i].Project == place || m.rows[i].Org == place {
			m.rows[i].At = m.rows[i].At.Add(-d)
		}
	}
}
