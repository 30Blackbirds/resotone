package lists

import (
	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// What the stores write in Activity (US-R341). An entry names the list, never a
// value in it.

func entry(a activity.Named[activity.None], tenant uuid.UUID, l List) activity.Entry {
	return a.In(tenant, l.ID, l.Label, activity.None{})
}

func counted(a activity.Named[activity.Count], tenant uuid.UUID, l List, n int) activity.Entry {
	return a.In(tenant, l.ID, l.Label, activity.Count{Count: n})
}

// SetActivity makes the in-memory store write its entries to log. Call it
// before the store is used; nil writes none.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore) { m.log = log }
