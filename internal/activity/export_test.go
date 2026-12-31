package activity

import (
	"time"

	"github.com/google/uuid"
)

// PublishesSQL is the statement of Publishes, for its plan.
const PublishesSQL = publishesSQL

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

// Put adds rows as they are, for the contract tests.
func (m *MemoryStore) Put(rows ...Row) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows = append(m.rows, rows...)
}

// NextUsageWrite is how long Run waits, for its test.
var NextUsageWrite = nextUsageWrite
