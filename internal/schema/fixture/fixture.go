// Package fixture is an example content model: the types Resotone compiled in
// before components moved to the database (M3), kept as YAML for tests and for
// the dev seed. Nothing registers it on its own: a running Resotone serves
// only the components stored for each project. Migration 0020 copied this
// model, as rows, into every project that existed when it ran.
package fixture

import (
	"embed"
	"io/fs"
	"slices"

	"github.com/30blackbirds/resotone/internal/schema"
)

//go:embed blocks.yaml types demo
var files embed.FS

// Registry loads the example model (blocks.yaml and types/).
func Registry() (*schema.Registry, error) { return schema.Load(files) }

// WithDemo loads the example model plus the demo types (album, band, tour).
func WithDemo() (*schema.Registry, error) {
	demo, err := fs.Sub(files, "demo")
	if err != nil {
		return nil, err
	}
	return schema.Load(files, demo)
}

// WithImageAlt is Registry with an image component that has its own alt text,
// as projects made before alt text moved to the file still have it.
func WithImageAlt() *schema.Registry {
	model := Components(Must())
	for i, c := range model {
		if c.Name == "image" {
			model[i].Fields = append(slices.Clone(c.Fields), schema.Field{Name: "alt", Type: "string", I18n: true})
		}
	}
	return schema.Build(model)
}

// Must is Registry for tests, panicking on a broken fixture.
func Must() *schema.Registry {
	r, err := Registry()
	if err != nil {
		panic(err)
	}
	return r
}

// Components turns a YAML-loaded registry into components (schema.Registry.Model):
// a doc-type becomes a content type (a singleton a Global component) and a
// block a nestable component. A block and a doc-type may share a name (the
// fixture's quiz is both); they stay two components, as migration 0020
// stored them.
func Components(r *schema.Registry) []schema.Component { return r.Model() }

// Text is a rich text of one paragraph with these words, for tests.
func Text(words string) []any {
	return []any{map[string]any{
		"_type": "block", "_key": "b", "style": "normal", "markDefs": []any{},
		"children": []any{map[string]any{"_type": "span", "_key": "s", "text": words, "marks": []any{}}},
	}}
}
