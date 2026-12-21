package schema

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// DefaultRegistry loads the example model in fixture/ for this package's own
// tests (the fixture package imports schema, so it cannot be imported here).
func DefaultRegistry() (*Registry, error) { return Load(os.DirFS("fixture")) }

// validateAll is the check a publish runs: the shape (ValidateDocument), then
// the rules (CheckRules), with every broken rule in one ErrInvalid.
func validateAll(r *Registry, typ string, body json.RawMessage) error {
	if err := ValidateDocument(r, typ, body); err != nil {
		return err
	}
	ps, err := CheckRules(r, typ, body, RuleOptions{})
	if err != nil {
		return err
	}
	if len(ps) == 0 {
		return nil
	}
	msgs := make([]string, 0, len(ps))
	for _, p := range ps {
		msgs = append(msgs, typ+"."+p.Path+" "+p.Rule+": "+p.Message)
	}
	return fmt.Errorf("%w: %s", ErrInvalid, strings.Join(msgs, "; "))
}
