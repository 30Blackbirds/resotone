package httpapi

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// What the picker for links and references asks the page tree (US-R234, US-R236).

type treeAnswer struct {
	Documents []content.TreeItem `json:"documents"`
	Total     *int               `json:"total"`
}

func (a treeAnswer) ids() []string {
	out := make([]string, 0, len(a.Documents))
	for _, d := range a.Documents {
		out = append(out, d.ID.String())
	}
	return out
}

// treeEnv is a project with two bands, an album and global settings.
type treeEnv struct {
	globalsEnv
	bands  []string
	album  string
	global string
}

func newTreeEnv(t *testing.T) treeEnv {
	t.Helper()
	e := treeEnv{globalsEnv: newGlobalsEnv(t)}
	for _, typ := range []string{"band", "album"} {
		e.component(t, typ, schema.KindContentType, schema.Field{Name: "title", Type: schema.TypeString})
	}
	create := func(typ, title string) string {
		rec := do(t, e.h, http.MethodPost, "/api/v1/documents", tenantA, map[string]any{"type": typ, "title": title})
		wantStatus(t, rec, http.StatusCreated, "create "+typ)
		return decodeAs[content.Document](t, rec).ID.String()
	}
	e.bands = []string{create("band", testfake.Band(0).Name), create("band", testfake.Band(1).Name)}
	e.album = create("album", plainTitle)
	e.global = e.save(t, "General", map[string]any{"siteName": siteName}, 0).ID.String()
	return e
}

func (e treeEnv) tree(t *testing.T, tenant, query string) treeAnswer {
	t.Helper()
	rec := do(t, e.h, http.MethodGet, "/api/v1/documents/tree?"+query, tenant, nil)
	wantStatus(t, rec, http.StatusOK, "tree?"+query)
	return decodeAs[treeAnswer](t, rec)
}

func same(got, want []string) bool {
	got, want = slices.Clone(got), slices.Clone(want)
	slices.Sort(got)
	slices.Sort(want)
	return slices.Equal(got, want)
}

func TestTreeOfSeveralTypes(t *testing.T) {
	e := newTreeEnv(t)
	all := append(slices.Clone(e.bands), e.album)
	for query, want := range map[string][]string{
		"":                            all,
		"type=":                       all,
		"type=band":                   e.bands,
		"type=band&type=album":        all,
		"type=nothing":                {},
		"type=General":                {},
		"type=General&globals=true":   {e.global},
		"globals=true":                append(slices.Clone(all), e.global),
		"type=band&type=album&q=havn": {e.album},
	} {
		if got := e.tree(t, tenantA, query); !same(got.ids(), want) || got.Total != nil {
			t.Errorf("tree?%s = %v (total %v), want %v", query, got.ids(), got.Total, want)
		}
	}
}

// A global has no address of its own on a site.
func TestTreeGivesAGlobalNoAddress(t *testing.T) {
	e := newTreeEnv(t)
	got := e.tree(t, tenantA, "type=General&globals=true").Documents
	if len(got) != 1 || got[0].Slug != "" || got[0].Title != "General" {
		t.Errorf("the global = %+v", got)
	}
}

func TestTreeWithALimitSaysHowManyThereAre(t *testing.T) {
	e := newTreeEnv(t)
	all := e.tree(t, tenantA, "").ids()
	for limit, want := range map[int][]string{1: all[:1], 2: all[:2], 200: all} {
		got := e.tree(t, tenantA, "limit="+strconv.Itoa(limit))
		// The global is not one of them, so it is not counted either.
		if !slices.Equal(got.ids(), want) || got.Total == nil || *got.Total != len(all) {
			t.Errorf("limit %d = %v of %v, want %v of %d", limit, got.ids(), got.Total, want, len(all))
		}
	}
}

func TestTreeByID(t *testing.T) {
	e := newTreeEnv(t)
	binned := e.bands[1]
	wantStatus(t, do(t, e.h, http.MethodDelete, "/api/v1/documents/"+binned, tenantA, nil), http.StatusOK, "bin")
	query := url.Values{"id": {e.album, e.bands[0], binned, e.global, uuid.NewString()}}.Encode()

	if got := e.tree(t, tenantA, query).ids(); !same(got, []string{e.album, e.bands[0]}) {
		t.Errorf("by id = %v, want the album and the band that is there", got)
	}
	if got := e.tree(t, tenantA, query+"&globals=true").ids(); !same(got, []string{e.album, e.bands[0], e.global}) {
		t.Errorf("by id with globals = %v", got)
	}
	if got := e.tree(t, tenantB, query+"&globals=true").ids(); len(got) != 0 {
		t.Errorf("from another project = %v, want none", got)
	}
}

func TestTreeRefusesABadQuestion(t *testing.T) {
	e := newTreeEnv(t)
	many := func(name, value string) string {
		return strings.Repeat("&"+name+"="+value, maxTreeNamed+1)[1:]
	}
	for query, word := range map[string]string{
		"limit=0":                    "limit",
		"limit=201":                  "limit",
		"limit=ten":                  "limit",
		"status=live":                "status",
		"id=":                        "id",
		"id=midnat-havn":             "id",
		many("id", uuid.NewString()): "id",
		many("type", "band"):         "type",
	} {
		rec := do(t, e.h, http.MethodGet, "/api/v1/documents/tree?"+query, tenantA, nil)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), `"error":"`+word) {
			t.Errorf("tree?%.40s = %d %s, want a 400 about %s", query, rec.Code, rec.Body, word)
		}
	}
}
