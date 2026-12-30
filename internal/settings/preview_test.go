package settings

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func previewAt(name string) PreviewAddress {
	return PreviewAddress{Name: name, URL: "https://" + strings.ToLower(name) + "." + host + "/preview?path={path}&token={token}"}
}

// US-R311: a name is needed and is the project's only one, and every address
// keeps the rules of ValidatePreviewURL.
func TestCheckPreviewAddresses(t *testing.T) {
	production, local := previewAt("Production"), PreviewAddress{Name: "Local", URL: "http://localhost:3000/preview/{type}/{slug}?token={token}"}
	got, err := CheckPreviewAddresses([]PreviewAddress{{Name: " Production ", URL: " " + production.URL + "\n"}, local})
	if err != nil || !reflect.DeepEqual(got, []PreviewAddress{production, local}) {
		t.Errorf("two addresses = %v, %v", got, err)
	}
	if got, err := CheckPreviewAddresses(nil); err != nil || got == nil || len(got) != 0 {
		t.Errorf("none = %v, %v; want an empty list", got, err)
	}
	// It cannot name the page, and is saved all the same: Studio warns.
	if _, err := CheckPreviewAddresses([]PreviewAddress{{Name: "Front", URL: "https://" + host + "/?token={token}"}}); err != nil {
		t.Errorf("an address that names no page = %v, want it kept", err)
	}

	for why, bad := range map[string]PreviewAddress{
		PreviewNameRequired: {Name: "  ", URL: local.URL},
		PreviewNameTooLong:  {Name: strings.Repeat("å", MaxPreviewNameLength+1), URL: local.URL},
		PreviewNameTaken:    {Name: "production", URL: local.URL},
		PreviewURLInvalid:   {Name: "Local", URL: "http://localhost:3000/preview?path={path}"},
	} {
		_, err := CheckPreviewAddresses([]PreviewAddress{production, bad})
		var refused *PreviewAddressError
		if !errors.As(err, &refused) || refused.Index != 1 || refused.Code != why || refused.Error() == "" {
			t.Errorf("%s: refused = %+v (%v)", why, refused, err)
		}
	}
	long := PreviewAddress{Name: "Long", URL: local.URL + strings.Repeat("x", MaxPreviewURLLength)}
	if _, err := CheckPreviewAddresses([]PreviewAddress{long}); err == nil {
		t.Error("an address longer than the limit is kept")
	}
	if _, err := CheckPreviewAddresses(make([]PreviewAddress, MaxPreviewAddresses+1)); !errors.Is(err, ErrTooManyPreviewAddresses) {
		t.Errorf("too many = %v", err)
	}
}

// What a client that knows of one address does to a project that has several.
func TestWithFirstPreviewURL(t *testing.T) {
	a, b := previewAt("Main"), previewAt("Staging")
	const other = "https://other.example/p?token={token}"
	for _, c := range []struct {
		what string
		all  []PreviewAddress
		set  string
		want []PreviewAddress
	}{
		{"the first one is made", nil, other, []PreviewAddress{{Name: "Production", URL: other}}},
		{"the first one is changed", []PreviewAddress{a, b}, other, []PreviewAddress{{Name: "Main", URL: other}, b}},
		{"the first one is taken away", []PreviewAddress{a, b}, "", []PreviewAddress{b}},
		{"there is nothing to take away", nil, "", nil},
	} {
		if got := WithFirstPreviewURL(c.all, c.set); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %v, want %v", c.what, got, c.want)
		}
	}
	if a != previewAt("Main") {
		t.Error("the list that was given is changed")
	}
}

// checkPreviewAddresses is what both stores do.
func checkPreviewAddresses(t *testing.T, s Store) {
	t.Helper()
	ctx := context.Background()
	a, b := uuid.New(), uuid.New()
	set := func(tenant uuid.UUID, all ...PreviewAddress) {
		t.Helper()
		if err := s.SetPreviewAddresses(ctx, tenant, all); err != nil {
			t.Fatal(err)
		}
	}
	want := func(when string, tenant uuid.UUID, all ...PreviewAddress) {
		t.Helper()
		if got, err := s.PreviewAddresses(ctx, tenant); err != nil || len(got) != len(all) || (len(all) > 0 && !reflect.DeepEqual(got, all)) {
			t.Errorf("%s: addresses = %v, %v; want %v", when, got, err, all)
		}
	}
	want("no row", a)
	if err := s.SetLanguageChoice(ctx, a, LanguageChoice{Locales: []string{"da"}}); err != nil {
		t.Fatal(err)
	}
	want("a row without any", a)
	in := []PreviewAddress{previewAt("Production"), previewAt("Staging"), previewAt("Local")}
	set(a, in...)
	in[0].Name, in[1].Name = "changed", "changed"
	want("three, in their order", a, previewAt("Production"), previewAt("Staging"), previewAt("Local"))
	want("another project", b)
	set(b, previewAt("Site"))
	want("after the other project wrote", a, previewAt("Production"), previewAt("Staging"), previewAt("Local"))
	set(a, previewAt("Local"), previewAt("Staging"))
	want("one taken away and the order changed", a, previewAt("Local"), previewAt("Staging"))
	if got, err := s.LanguageChoice(ctx, a); err != nil || len(got.Locales) != 1 {
		t.Errorf("languages after the addresses changed = %v, %v", got, err)
	}
	set(a)
	want("cleared", a)
	want("the other project", b, previewAt("Site"))
}

func TestMemoryStorePreviewAddresses(t *testing.T) { checkPreviewAddresses(t, NewMemoryStore()) }
