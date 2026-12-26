package fixture

import (
	"testing"

	"github.com/30blackbirds/resotone/internal/schema"
)

func TestTheExampleModelLoads(t *testing.T) {
	r := Must()
	if _, ok := r.DocType("page"); !ok {
		t.Fatal("the example model has no page")
	}
	if _, ok := r.DocType("band"); ok {
		t.Fatal("the demo types are opt-in, yet band is in the plain model")
	}
	demo, err := WithDemo()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := demo.DocType("band"); !ok {
		t.Fatal("WithDemo has no band")
	}
	// Every component the model turns into passes the settings check, so a
	// project seeded from it can be edited without first fixing its model.
	cs := Components(demo)
	quiz := 0
	for _, c := range cs {
		if c.Name == "quiz" {
			quiz++
		}
	}
	if quiz != 2 {
		t.Fatalf("quiz components = %d; want the doc-type and the block", quiz)
	}
	for _, c := range cs {
		if c.Kind == schema.KindNestable && c.Name == "quiz" {
			continue // shares its name with the doc-type: grandfathered, not creatable
		}
		if err := schema.CheckComponent(cs, c); err != nil {
			t.Errorf("%s (%s): %v", c.Name, c.Kind, err)
		}
	}
}

// Alt text is on the file; only a project from before that keeps a field for
// it beside the image (US-R282).
func TestImageHasNoAltFieldOfItsOwn(t *testing.T) {
	hasAlt := func(r *schema.Registry) bool {
		for _, c := range r.Model() {
			for _, f := range c.Fields {
				if c.Name == "image" && f.Name == "alt" {
					return true
				}
			}
		}
		return false
	}
	if hasAlt(Must()) {
		t.Error("the example model has an alt field beside the image")
	}
	if !hasAlt(WithImageAlt()) {
		t.Error("WithImageAlt has no alt field beside the image")
	}
}
