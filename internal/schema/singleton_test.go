package schema

import (
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSingletonSlug(t *testing.T) {
	for in, want := range map[string]string{
		"siteSettings": "sitesettings", "about_page": "about-page", "now page": "now-page",
		"About": "about", "a--b": "a-b", "_x_": "x", "v2": "v2", "___": "",
	} {
		if got := SingletonSlug(in); got != want {
			t.Errorf("SingletonSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSingletonFlagIsLoadedAndServed(t *testing.T) {
	fsys := fstest.MapFS{
		"blocks.yaml":             {Data: []byte("blocks: []\n")},
		"types/siteSettings.yaml": {Data: []byte("type: siteSettings\nsingleton: true\nfields:\n  - { name: tagline, type: string }\n")},
		"types/post.yaml":         {Data: []byte("type: post\nfields:\n  - { name: x, type: string }\n")},
	}
	r, err := Load(fsys)
	if err != nil {
		t.Fatal(err)
	}
	s, _ := r.DocType("siteSettings")
	if !s.Singleton || s.Slug != "sitesettings" {
		t.Fatalf("singleton not loaded: %+v", s)
	}
	b, _ := json.Marshal(s)
	if !strings.Contains(string(b), `"singleton":true`) || !strings.Contains(string(b), `"slug":"sitesettings"`) {
		t.Errorf("schema JSON lacks singleton/slug: %s", b)
	}
	// A normal type's JSON is unchanged: no singleton or slug key.
	p, _ := r.DocType("post")
	b, _ = json.Marshal(p)
	if strings.Contains(string(b), "singleton") || strings.Contains(string(b), `"slug"`) {
		t.Errorf("normal type JSON changed: %s", b)
	}
}

func TestSingletonLoadRejections(t *testing.T) {
	for name, files := range map[string]fstest.MapFS{
		"reserved name": {"types/singleton.yaml": {Data: []byte("type: singleton\nfields: []\n")}},
		"no slug":       {"types/x.yaml": {Data: []byte("type: ___\nsingleton: true\nfields: []\n")}},
	} {
		files["blocks.yaml"] = &fstest.MapFile{Data: []byte("blocks: []\n")}
		if _, err := Load(files); err == nil {
			t.Errorf("%s: Load accepted it", name)
		}
	}
}

// None of the shipped types is a singleton, so they behave as before.
func TestShippedTypesAreNotSingletons(t *testing.T) {
	for _, dt := range reg(t).DocTypes() {
		if dt.Singleton || dt.Slug != "" {
			t.Errorf("shipped type %s became a singleton", dt.Type)
		}
	}
}
