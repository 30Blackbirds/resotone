package duplicate

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// Every place a value can point from, once at something that is copied and
// once at something that is not (US-R319).
func TestIdsPointAtTheCopy(t *testing.T) {
	in, out, gone, foreign := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	m := ids{in: out}
	m.left(gone)
	m.left(in) // what is copied stays copied
	fill := strings.NewReplacer("IN", in.String(), "UP", strings.ToUpper(in.String()), "OUT", out.String(), "GONE", gone.String(), "FOREIGN", foreign.String())
	for name, c := range map[string]struct{ value, want string }{
		"a reference":              {`{"page":"IN"}`, `{"page":"OUT"}`},
		"in capitals":              {`{"page":"UP"}`, `{"page":"OUT"}`},
		"one that is not copied":   {`{"page":"GONE","n":1}`, `{"n":1}`},
		"an id of nobody":          {`{"page":"FOREIGN"}`, `{"page":"FOREIGN"}`},
		"a list of references":     {`{"pages":["IN","GONE","IN"]}`, `{"pages":["OUT","OUT"]}`},
		"an asset":                 {`{"photo":{"asset":"IN","alt":"x"}}`, `{"photo":{"alt":"x","asset":"OUT"}}`},
		"an asset not copied":      {`{"photo":{"asset":"GONE","alt":"x"},"n":1}`, `{"n":1}`},
		"a field called asset":     {`{"asset":"GONE","heading":"x","n":1}`, `{"heading":"x","n":1}`},
		"a link":                   {`{"cta":{"kind":"page","target":"IN"}}`, `{"cta":{"kind":"page","target":"OUT"}}`},
		"a link not copied":        {`{"cta":{"kind":"page","target":"GONE","newTab":true}}`, `{"cta":{"kind":"page","newTab":true,"target":""}}`},
		"a navigation":             {`{"items":[{"_key":"a","label":"Tour","link":{"kind":"page","target":"IN"}}]}`, `{"items":[{"_key":"a","label":"Tour","link":{"kind":"page","target":"OUT"}}]}`},
		"a wrapped reference":      {`{"module":{"ref":{"type":"card","id":"IN"}}}`, `{"module":{"ref":{"id":"OUT","type":"card"}}}`},
		"an older rich text":       {`{"text":"<p>See <a href=\"/p/IN\">it</a></p>"}`, `{"text":"<p>See <a href=\"/p/OUT\">it</a></p>"}`},
		"an older one, not copied": {`{"text":"<p>See <a href=\"/p/GONE\">it</a></p>"}`, `{"text":"<p>See <a href=\"/p/\">it</a></p>"}`},
		"an address with an id":    {`{"src":"/assets/GONE-a.png"}`, `{}`},
		"numbers as written":       {`{"n":12345678901234567890.10}`, `{"n":12345678901234567890.10}`},
		"nothing":                  {``, ``},
		"no object":                {`"GONE"`, ``},
		"a rich text": {
			`[{"_type":"block","markDefs":[{"_key":"a","_type":"link","kind":"page","target":"GONE"},{"_key":"b","_type":"link","kind":"page","target":"IN"}],
				"children":[{"text":"one","marks":["a","strong"]},{"text":"two","marks":["b"]}]},{"_type":"image","asset":"GONE","alt":"x"},{"_type":"image","asset":"IN"}]`,
			`[{"_type":"block","children":[{"marks":["strong"],"text":"one"},{"marks":["b"],"text":"two"}],
				"markDefs":[{"_key":"b","_type":"link","kind":"page","target":"OUT"}]},{"_type":"image","asset":"OUT"}]`,
		},
	} {
		got, err := m.raw(json.RawMessage(fill.Replace(c.value)))
		want := strings.NewReplacer("\n", "", "\t", "").Replace(fill.Replace(c.want))
		plain := strings.NewReplacer("\\u003c", "<", "\\u003e", ">").Replace(string(got))
		if err != nil || plain != want {
			t.Errorf("%s:\n got %s, %v\nwant %s", name, plain, err, want)
		}
	}
	if _, err := m.raw(json.RawMessage(`{`)); err == nil {
		t.Error("broken JSON was read")
	}
	if first := m.copied(gone); m.copied(in) != out || first == uuid.Nil || first != m.copied(gone) {
		t.Error("an id is not given once")
	}
}
