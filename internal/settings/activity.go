package settings

import (
	"slices"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// What the stores write in Activity (US-R341). An entry says what was changed,
// or how many there are now, never a preview address or another value. name is
// the project's; the memory store knows none.

func updated(project uuid.UUID, name string, fields ...string) activity.Entry {
	return activity.ProjectUpdated.In(project, project, name, activity.Changed{Fields: fields})
}

func languagesChanged(project uuid.UUID, name string, languages int) activity.Entry {
	return activity.ProjectLanguagesChanged.In(project, project, name, activity.Count{Count: languages})
}

func mediaRulesChanged(project uuid.UUID, name string) activity.Entry {
	return activity.ProjectMediaRulesChanged.In(project, project, name, activity.None{})
}

func previewAddressesSet(project uuid.UUID, name string, addresses int) activity.Entry {
	return activity.ProjectPreviewAddressesSet.In(project, project, name, activity.Count{Count: addresses})
}

func approvalRequiredSet(project uuid.UUID, name string, on bool) activity.Entry {
	return activity.ProjectApprovalRequiredSet.In(project, project, name, activity.Required{Required: on})
}

func (l LanguageChoice) equal(o LanguageChoice) bool {
	return slices.Equal(l.Locales, o.Locales) && l.Default == o.Default && l.Fallback == o.Fallback
}

func (r MediaRules) equal(o MediaRules) bool {
	return r.MaxBytes == o.MaxBytes && slices.Equal(r.AllowedTypes, o.AllowedTypes) && r.RequireAlt == o.RequireAlt
}

// SetActivity makes the in-memory store write its entries to log. Call it
// before the store is used; nil writes none.
func (m *MemoryStore) SetActivity(log *activity.MemoryStore) { m.log = log }
