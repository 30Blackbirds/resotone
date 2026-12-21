package schema

import (
	"encoding/json"
	"errors"
	"testing"
)

// shapeModel has one field of each shape the M3 field types add.
func shapeModel() *Registry {
	return Build([]Component{
		{Name: "doc", Kind: KindContentType, Fields: []Field{
			{Name: "link", Type: TypeLink},
			{Name: "hero", Type: TypeComponent, Component: "hero"},
			{Name: "color", Type: TypeEnum, Options: []string{"red"}},
			{Name: "colors", Type: TypeEnum, Options: []string{"red"}, Multiple: true},
			{Name: "at", Type: TypeDate, IncludeTime: true},
			{Name: "day", Type: TypeDate},
			{Name: "gallery", Type: TypeAsset, Multiple: true},
		}},
		{Name: "hero", Kind: KindNestable, Fields: []Field{{Name: "heading", Type: TypeString}}},
	})
}

func TestValidateDocumentShapes(t *testing.T) {
	r := shapeModel()
	tests := []struct {
		name string
		body string
		ok   bool
	}{
		{"link", `{"link":{"kind":"url","target":"https://x.dk","newTab":true}}`, true},
		{"link without newTab", `{"link":{"kind":"page","target":""}}`, true},
		{"link kind not yet allowed by the field is a rule, not a shape", `{"link":{"kind":"email","target":"x"}}`, true},
		{"link not an object", `{"link":"https://x.dk"}`, false},
		{"link unknown key", `{"link":{"kind":"url","target":"x","rel":"nofollow"}}`, false},
		{"link unknown kind", `{"link":{"kind":"phone","target":"x"}}`, false},
		{"link missing kind", `{"link":{"target":"x"}}`, false},
		{"link target not a string", `{"link":{"kind":"url","target":5}}`, false},
		{"link newTab not a boolean", `{"link":{"kind":"url","target":"x","newTab":"yes"}}`, false},

		{"component", `{"hero":{"_type":"hero","heading":"h"}}`, true},
		{"component of another type is a rule", `{"hero":{"_type":"ghost","anything":1}}`, true},
		{"component not an object", `{"hero":[]}`, false},
		{"component without _type", `{"hero":{"heading":"h"}}`, false},
		{"component field of the wrong shape", `{"hero":{"_type":"hero","heading":5}}`, false},
		{"component unknown field", `{"hero":{"_type":"hero","teaser":"t"}}`, false},

		{"one choice", `{"color":"blue"}`, true},
		{"one choice not a string", `{"color":["red"]}`, false},
		{"several choices", `{"colors":["red","blue"]}`, true},
		{"several choices not a list", `{"colors":"red"}`, false},
		{"several choices, one not a string", `{"colors":["red",1]}`, false},

		{"date and time", `{"at":"2026-01-31T09:30:00+01:00"}`, true},
		{"date and time given a date", `{"at":"2026-01-31"}`, false},
		{"date and time not a string", `{"at":5}`, false},
		{"date", `{"day":"2026-02-28"}`, true},
		{"date that does not exist", `{"day":"2026-02-30"}`, false},
		{"date not a string", `{"day":true}`, false},

		{"gallery", `{"gallery":["a",{"asset":"b","alt":"B"}]}`, true},
		{"gallery not a list", `{"gallery":"a"}`, false},
		{"gallery item of the wrong shape", `{"gallery":["a",5]}`, false},

		{"null values are missing values", `{"link":null,"hero":null,"color":null}`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidateDocument(r, "doc", json.RawMessage(tc.body))
			if tc.ok && err != nil {
				t.Fatalf("want ok, got %v", err)
			}
			if !tc.ok && !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
		})
	}
}
