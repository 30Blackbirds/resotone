package schema

import "testing"

// US-R154: which name a site and a preview find a renamed global component by.
func TestARenamedGlobalIsAskedForByItsOldName(t *testing.T) {
	r := Build([]Component{
		{Name: "Top", Kind: KindGlobal, LiveName: "Header"},
		{Name: "Footer", Kind: KindGlobal},
		{Name: "page", Kind: KindContentType},
	})
	for _, c := range []struct {
		name            string
		published, seen string
	}{
		{"Header", "Top", "Top"},
		{"Top", "Header", "Top"}, // no documents have that type: not found
		{"Footer", "Footer", "Footer"},
		{"page", "page", "page"},
	} {
		if got := r.AskedType(c.name, false); got != c.published {
			t.Errorf("AskedType(%s) = %s, want %s", c.name, got, c.published)
		}
		if got := r.AskedType(c.name, true); got != c.seen {
			t.Errorf("AskedType(%s, draft) = %s, want %s", c.name, got, c.seen)
		}
	}
	for typ, want := range map[string]string{"Top": "Header", "Footer": "Footer", "page": "page"} {
		if got := r.DeliveredName(typ); got != want {
			t.Errorf("DeliveredName(%s) = %s, want %s", typ, got, want)
		}
	}
	var none *Registry
	if none.AskedType("page", false) != "page" || none.DeliveredName("page") != "page" {
		t.Error("a project without a model changes a name")
	}
}
