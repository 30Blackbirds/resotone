package activity_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

func TestMemoryStore(t *testing.T) {
	open := func(*testing.T) rig {
		m := activity.NewMemoryStore()
		return rig{
			store: m, rows: m.Rows, age: m.Age, put: m.Put,
			record: func(ctx context.Context, _ uuid.UUID, entries ...activity.Entry) error {
				for _, e := range entries {
					m.Record(ctx, e)
				}
				return nil
			},
		}
	}
	contract(t, open)
	feedContract(t, open)
}

// A memory store that was given no log changes things without one.
func TestNoMemoryStoreRecordsNothing(t *testing.T) {
	var none *activity.MemoryStore
	none.Record(context.Background(), activity.TagCreated.In(uuid.New(), uuid.New(), "", activity.None{}))
}
