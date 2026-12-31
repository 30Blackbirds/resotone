// Package gettingstarted remembers how far a project is with Getting started
// (US-R300 to US-R306): the steps marked as done and the kind of site, which
// the project shares, and who took the guide out of their menu bar. A mark is
// what a person said; nothing here checks that the step was carried out.
package gettingstarted

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
)

// ErrInvalid is a step, a source or a framework that does not exist.
var ErrInvalid = errors.New("gettingstarted: invalid")

// The steps that can be marked. "page" is in the steps of developers and of
// editors alike, so it is one mark.
var steps = []string{"components", "page", "app", "content", "preview", "rebuild", "team", "images", "publish"}

var (
	sources    = []string{"new", "existing"}
	frameworks = []string{"nuxt", "next", "astro", "sveltekit", "other"}
)

// State is how far a project is, as one person sees it. Source and Framework
// are "" until someone chose.
type State struct {
	Done      []string `json:"done"`
	Source    string   `json:"source"`
	Framework string   `json:"framework"`
	Dismissed bool     `json:"dismissed"`
}

// Change is what to change; what it leaves out stays as it is.
type Change struct {
	Done      map[string]bool `json:"done"`
	Source    *string         `json:"source"`
	Framework *string         `json:"framework"`
}

// Check returns ErrInvalid, with the reason, for a change that names something
// that does not exist, or that changes nothing.
func (c Change) Check() error {
	for step := range c.Done {
		if !slices.Contains(steps, step) {
			return fmt.Errorf("%w: %q is not a step", ErrInvalid, step)
		}
	}
	if c.Source != nil && !slices.Contains(sources, *c.Source) {
		return fmt.Errorf("%w: %q is not a source", ErrInvalid, *c.Source)
	}
	if c.Framework != nil && !slices.Contains(frameworks, *c.Framework) {
		return fmt.Errorf("%w: %q is not a framework", ErrInvalid, *c.Framework)
	}
	if len(c.Done) == 0 && c.Source == nil && c.Framework == nil {
		return fmt.Errorf("%w: nothing to change", ErrInvalid)
	}
	return nil
}

// split is the steps the change marks and those it takes the mark from.
func (c Change) split() (on, off []string) {
	on, off = []string{}, []string{}
	for step, done := range c.Done {
		if done {
			on = append(on, step)
		} else {
			off = append(off, step)
		}
	}
	return on, off
}

// Store keeps the state. Every call is for one project (tenant).
type Store interface {
	// Get is the project's state as person sees it.
	Get(ctx context.Context, tenant, person uuid.UUID) (State, error)
	// Update changes the project's marks and choices, one by one: two people who
	// mark different steps at the same time both keep their mark.
	Update(ctx context.Context, tenant uuid.UUID, c Change) error
	// SetDismissed takes the guide out of the person's menu bar, or puts it back.
	SetDismissed(ctx context.Context, tenant, person uuid.UUID, dismissed bool) error
}
