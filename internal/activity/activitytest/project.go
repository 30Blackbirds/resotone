package activitytest

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/testfake"
)

// Who makes the changes in ProjectRoutes: an admin, or an API key where one may.
// AReviewer answers reviews; AViewer is refused.
const (
	AnAdmin   = "admin"
	AReviewer = "reviewer"
	AViewer   = "viewer"
	AKey      = "key"
)

// Upload is the body of a request that sends a file.
type Upload struct {
	Name string
	Data []byte
}

// secret is in everything ProjectRoutes sends that may be in no entry: the values of
// fields, comments, names of files, addresses and secrets.
const secret = "canary"

// Site is a project that ProjectRoutes changes.
type Site struct {
	ID uuid.UUID
	// Name is the project's, as its settings know it.
	Name string
	// ByKey lets an API key make the changes it may, and refuses it the others.
	ByKey bool
	// FailCalls sends the webhook calls that wait, for the last time, to a
	// receiver that answers 500.
	FailCalls func()
}

// project makes the changes of ProjectRoutes.
type project struct {
	*Feed
	Site
	// made are secrets that the API made.
	made []string
}

// ProjectRoutes makes every change that a route can make inside one project,
// and checks its entries in Activity. It ends with Covered, and with a search
// for what an entry may not hold.
func ProjectRoutes(f *Feed, site Site) {
	f.T.Helper()
	p := &project{Feed: f, Site: site}
	p.components()
	p.pages()
	p.reviews()
	p.comments()
	p.media()
	p.lists()
	p.tags()
	p.globals()
	p.settings()
	p.keys()
	p.webhooks()
	Covered(f.T, false, f.Written)
	f.HoldsNone(append(p.made, secret)...)
}

type object = map[string]any

// thing is a part of the answers this needs.
type thing struct {
	ID           uuid.UUID
	Version      int
	Revision     int
	Slug         string
	DraftVersion int
	Key          string
	Secret       string
	Component    *thing
	Review       *thing
}

// make makes one change, which writes want in the project. As a key it is made
// by the key when people is false; when it is true the key is refused too.
func (p *project) make(people bool, route string, path []string, body any, want ...string) thing {
	p.T.Helper()
	as := AnAdmin
	others := []string{AViewer}
	if p.ByKey && !people {
		as = AKey
	} else if p.ByKey {
		others = append(others, AKey)
	}
	return p.change(as, others, Change{Route: route, Path: path, Body: body}, want...)
}

func (p *project) change(as string, others []string, c Change, want ...string) thing {
	p.T.Helper()
	c.Project, c.Want = p.ID, Entries{p.ID: want}
	p.Others = others
	return p.read(p.Make(as, c))
}

// free makes a change that a Viewer may make too, on another thing.
func (p *project) free(as, route string, path []string, body any, want ...string) thing {
	p.T.Helper()
	nowhere := slices.Clone(path)
	nowhere[0] = uuid.NewString()
	return p.change(as, nil, Change{Route: route, Path: path, Body: body, Refused: nowhere}, want...)
}

// same makes a request that changes nothing.
func (p *project) same(route string, path []string, body any) thing {
	p.T.Helper()
	return p.read(p.Same(AnAdmin, Change{Route: route, Path: path, Project: p.ID, Body: body}))
}

func (p *project) read(a Answer) (out thing) {
	p.T.Helper()
	if len(a.Body) > 0 && a.Body[0] == '{' {
		a.JSON(p.T, &out)
	}
	if out.Component != nil {
		out.ID, out.Version = out.Component.ID, out.Component.Version
	}
	for _, s := range []string{out.Key, out.Secret} {
		if s != "" {
			p.made = append(p.made, s)
		}
	}
	return out
}

func on(ids ...uuid.UUID) []string {
	var out []string
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

func value(s string) object { return object{"title": secret + " " + s} }

func field(name, kind string) object { return object{"name": name, "type": kind} }

// with is o with some of it changed.
func with(o, changes object) object {
	out := maps.Clone(o)
	maps.Copy(out, changes)
	return out
}

// components makes the content type "page" that the pages are of, and changes
// another one.
func (p *project) components() {
	page := p.make(true, "POST /api/v1/components", nil, object{"name": "page", "kind": "content_type"}, "component.created page")
	p.make(true, "POST /api/v1/components/{id}/fields", on(page.ID), field("title", "string"), `field.added page {"field":"title"}`)

	c := p.make(true, "POST /api/v1/components", nil, object{"name": "event", "kind": "content_type"}, "component.created event")
	at := on(c.ID)
	save := func(fields ...object) object { return object{"version": c.Version, "fields": fields} }
	c = p.make(true, "PUT /api/v1/components/{id}", at, save(field("one", "string"), field("two", "string"), field("three", "string")),
		`field.added event {"field":"one"}`, `field.added event {"field":"two"}`, `field.added event {"field":"three"}`)
	c = p.make(true, "PUT /api/v1/components/{id}", at,
		save(with(field("first", "string"), object{"renamedFrom": "one"}), field("two", "number"), with(field("three", "string"), object{"label": secret})),
		`field.renamed event {"from":"one","to":"first"}`, `field.type_changed event {"field":"two"}`, `component.updated event {"fields":["three"]}`)
	c = p.same("PUT /api/v1/components/{id}", at, save(field("first", "string"), field("two", "number"), with(field("three", "string"), object{"label": secret})))
	c = p.make(true, "DELETE /api/v1/components/{id}/fields/{field}", []string{at[0], "two", "?version=" + strconv.Itoa(c.Version)}, nil, `field.deleted event {"field":"two"}`)
	c = p.make(true, "POST /api/v1/components/{id}/fields/{field}/restore", []string{at[0], "two", "?version=" + strconv.Itoa(c.Version)}, nil, `field.restored event {"field":"two"}`)
	c = p.make(true, "PATCH /api/v1/components/{id}", at, object{"name": "concert", "version": c.Version}, "component.renamed concert")
	p.make(true, "DELETE /api/v1/components/{id}", []string{at[0], "?version=" + strconv.Itoa(c.Version)}, nil, "component.deleted concert")
}

func (p *project) page(slug, title string) thing {
	p.T.Helper()
	return p.make(false, "POST /api/v1/documents", nil,
		object{"type": "page", "slug": slug, "title": title, "body": value("new")}, "document.created "+title)
}

func (p *project) pages() {
	title, other := testfake.Album(0).Title, testfake.Album(1).Title
	d := p.page("first", title)
	at := on(d.ID)
	p.make(true, "POST /api/v1/tags", nil, object{"name": "press"}, "tag.created press")
	folder := p.make(false, "POST /api/v1/document-folders", nil, object{"name": "Tours"}, "folder.created Tours")
	p.make(false, "PATCH /api/v1/document-folders/{id}", on(folder.ID), object{"name": "Tour"}, "folder.renamed Tour")

	p.make(false, "PUT /api/v1/documents/{id}/draft", at, object{"body": value("draft"), "slug": "page", "folderId": folder.ID},
		"document.draft_saved "+title, "document.slug_changed "+title, "document.moved "+title)
	p.same("PUT /api/v1/documents/{id}/draft", at, object{"body": value("draft")})
	p.make(false, "POST /api/v1/documents/{id}/publish", at, object{}, "document.published "+title)
	p.make(false, "POST /api/v1/documents/{id}/rename", at, object{"title": other}, "document.renamed "+other)
	p.make(false, "POST /api/v1/documents/{id}/discard", at, object{}, "document.changes_discarded "+title)
	p.make(false, "PATCH /api/v1/documents/{id}", at, object{"title": other, "tags": []string{}}, "document.published "+other)
	p.make(false, "PATCH /api/v1/documents/{id}", at, object{"tags": []string{"press"}}, "document.tags_changed "+other)
	p.make(false, "PUT /api/v1/documents/{id}", at, object{"type": "page", "title": title, "body": value("put")}, "document.published "+title)
	p.make(false, "PUT /api/v1/documents/{id}", at, object{"tags": []string{}}, "document.tags_changed "+title)
	p.make(false, "POST /api/v1/documents/{id}/unpublish", at, object{}, "document.unpublished "+title)
	p.make(false, "PATCH /api/v1/documents/{id}", at, object{"title": other}, "document.draft_saved "+other)
	p.make(false, "PUT /api/v1/documents/{id}", at, object{"type": "page", "title": title, "body": value("again")}, "document.draft_saved "+title)
	p.make(false, "POST /api/v1/documents/{id}/versions/{version}/restore", []string{at[0], "1"}, object{}, "document.version_restored "+title)
	p.make(false, "POST /api/v1/documents/{id}/schedule", at, object{"publishAt": time.Now().Add(time.Hour)}, "document.scheduled "+title)
	p.make(false, "DELETE /api/v1/documents/{id}/schedule", at, nil, activity.DocumentScheduleCancelled.Name()+" "+title)
	copied := p.make(false, "POST /api/v1/documents/{id}/duplicate", at, object{}, "document.duplicated "+title+" copy")
	p.make(false, "PUT /api/v1/documents/{id}/draft", on(copied.ID), object{"folderId": nil}, "document.moved "+title+" copy")
	p.make(false, "DELETE /api/v1/documents/{id}", at, nil, "document.deleted "+title)
	p.make(false, "DELETE /api/v1/document-folders/{id}", on(folder.ID), nil, "folder.deleted Tour")
	p.make(false, "POST /api/v1/documents/{id}/restore", at, object{}, "document.restored "+title)
	p.make(false, "DELETE /api/v1/documents/{id}", at, nil, "document.deleted "+title)
	p.make(false, "DELETE /api/v1/documents/{id}/permanent", at, nil, "document.purged "+title)
}

func (p *project) reviews() {
	title := testfake.Album(2).Title
	at := on(p.page("reviewed", title).ID)
	send := func() object {
		d := p.make(false, "POST /api/v1/documents/{id}/review", at, object{"message": secret}, "review.sent "+title)
		if d.Review == nil {
			p.T.Fatal("the page has no review")
		}
		return object{"revision": d.Review.Revision, "message": secret}
	}
	others := []string{AViewer}
	if p.ByKey {
		others = append(others, AKey)
	}
	p.change(AReviewer, others, Change{Route: "POST /api/v1/documents/{id}/review/send-back", Path: at, Body: send()}, "review.sent_back "+title)
	answer := send()
	delete(answer, "message")
	p.change(AReviewer, others, Change{Route: "POST /api/v1/documents/{id}/review/approve", Path: at, Body: answer}, "review.approved "+title)
}

func (p *project) comments() {
	title := testfake.Album(3).Title
	at := on(p.page("discussed", title).ID)
	text := func(s string) object { return object{"text": secret + " " + s} }
	line := func(action string, c thing) string { return fmt.Sprintf(`%s %s {"comment":%q}`, action, title, c.ID) }
	var root, reply thing
	add := func(route string, path []string, body any, action string) (c thing) {
		p.Others = nil
		p.Make(AnAdmin, Change{
			Route: route, Path: path, Project: p.ID, Body: body, Refused: on(uuid.New()),
			WantNew: func(a Answer) Entries { c = p.read(a); return Entries{p.ID: {line(action, c)}} },
		})
		return c
	}
	root = add("POST /api/v1/documents/{id}/comments", at, text("new"), "comment.created")
	reply = add("POST /api/v1/comments/{commentId}/replies", on(root.ID), text("reply"), "comment.replied")
	p.free(AnAdmin, "PATCH /api/v1/comments/{commentId}", on(root.ID), text("edited"), line("comment.edited", root))
	p.free(AnAdmin, "POST /api/v1/comments/{commentId}/resolve", on(root.ID), object{}, line("comment.resolved", root))
	p.same("POST /api/v1/comments/{commentId}/resolve", on(root.ID), object{})
	p.free(AnAdmin, "POST /api/v1/comments/{commentId}/reopen", on(root.ID), object{}, line("comment.reopened", root))
	p.free(AnAdmin, "DELETE /api/v1/comments/{commentId}", on(reply.ID), nil, line("comment.deleted", reply))
}

func picture(t testing.TB, size int) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (p *project) media() {
	file := Upload{Name: secret + ".png", Data: picture(p.T, 4)}
	at := on(p.make(false, "POST /api/v1/assets", nil, file, `media.uploaded {"type":"image"}`).ID)
	folder := p.make(false, "POST /api/v1/asset-folders", nil, object{"name": "Stage"}, "media.folder_created Stage")
	p.make(false, "PATCH /api/v1/asset-folders/{id}", on(folder.ID), object{"name": "Stages"}, "media.folder_renamed Stages")
	p.make(false, "PATCH /api/v1/assets/{id}", at, object{"alt": secret, "filename": secret + "-2.png", "folderId": folder.ID},
		`media.updated {"fields":["filename","alt"]}`, "media.moved")
	p.same("PATCH /api/v1/assets/{id}", at, object{"alt": secret})
	file.Data = picture(p.T, 5)
	p.make(false, "PUT /api/v1/assets/{id}/content", at, file, `media.replaced {"type":"image"}`)
	p.make(false, "PATCH /api/v1/assets/{id}", at, object{"folderId": nil}, "media.moved")
	p.make(false, "DELETE /api/v1/asset-folders/{id}", on(folder.ID), nil, "media.folder_deleted Stages")
	p.make(false, "DELETE /api/v1/assets/{id}", at, nil, "media.deleted")
	p.make(false, "POST /api/v1/assets/{id}/restore", at, object{}, "media.restored")
	p.make(false, "DELETE /api/v1/assets/{id}", at, nil, "media.deleted")
	p.make(true, "DELETE /api/v1/assets/{id}/permanent", at, nil, "media.purged")
}

func (p *project) lists() {
	at := []string{"venues"}
	names := func(s string) object { return object{"da": secret + " " + s} }
	p.make(true, "POST /api/v1/lists", nil, object{"name": "venues", "label": "Venues"}, "list.created Venues")
	p.make(true, "PATCH /api/v1/lists/{list}", at, object{"label": "Places"}, "list.renamed Places")
	p.make(true, "POST /api/v1/lists/{list}/entries", at,
		object{"entries": []object{{"value": "a", "names": names("a")}, {"value": "b", "names": names("b")}}}, `list.entries_added Places {"count":2}`)
	entry := []string{"venues", "a"}
	p.make(true, "PATCH /api/v1/lists/{list}/entries/{value}", entry, object{"names": names("c")}, "list.entry_updated Places")
	p.make(true, "POST /api/v1/lists/{list}/entries/{value}/move", entry, object{"position": 1}, "list.entry_moved Places")
	p.same("POST /api/v1/lists/{list}/entries/{value}/move", entry, object{"position": 1})
	p.make(true, "DELETE /api/v1/lists/{list}/entries/{value}", entry, nil, "list.entry_deleted Places")
	p.make(true, "POST /api/v1/lists/{list}/import", at, Upload{Name: secret + ".csv", Data: []byte("value,da\nx," + secret + "\n")}, `list.imported Places {"count":1}`)
	p.make(true, "DELETE /api/v1/lists/{list}", at, nil, "list.deleted Places")
}

func (p *project) tags() {
	p.make(true, "PATCH /api/v1/tags/{tag}", []string{"press"}, object{"name": "news", "label": "News"}, "tag.renamed News")
	p.make(true, "DELETE /api/v1/tags/{tag}", []string{"news"}, nil, `tag.deleted News {"count":0}`)
}

func (p *project) globals() {
	p.make(true, "POST /api/v1/globals", nil, object{"name": "Menu", "kind": "navigation"}, "global.navigation_created Menu")
	p.make(true, "PATCH /api/v1/globals/{component}", []string{"Menu"}, object{"name": "Header"}, "global.navigation_renamed Header")
	p.make(true, "DELETE /api/v1/globals/{component}", []string{"Header"}, nil, "global.navigation_removed Header")

	c := p.make(true, "POST /api/v1/components", nil, object{"name": "General", "kind": "global"}, "component.created General")
	p.make(true, "POST /api/v1/components/{id}/fields", on(c.ID), field("title", "string"), `field.added General {"field":"title"}`)
	p.make(true, "PATCH /api/v1/globals/{component}", []string{"General"}, object{"name": "Site"}, "global.renamed Site")
	at := []string{"Site"}
	p.make(false, "PUT /api/v1/globals/{component}/draft", at, object{"body": value("one")}, "global.draft_saved Site")
	p.make(false, "POST /api/v1/globals/{component}/publish", at, object{}, "global.published Site")
	p.make(false, "PUT /api/v1/globals/{component}/draft", at, object{"body": value("two")}, "global.draft_saved Site")
	p.make(false, "POST /api/v1/globals/{component}/discard", at, object{}, "global.changes_discarded Site")
	p.make(false, "PUT /api/v1/globals/{component}/draft", at, object{"body": value("three")}, "global.draft_saved Site")
	p.make(false, "POST /api/v1/globals/{component}/versions/{version}/restore", []string{"Site", "1"}, object{}, "global.version_restored Site")
}

// named is an entry about the project itself.
func (p *project) named(action, details string) string {
	if p.Name != "" {
		action += " " + p.Name
	}
	return strings.TrimSpace(action + " " + details)
}

func (p *project) settings() {
	home := p.page("home", "Home")
	p.make(false, "POST /api/v1/documents/{id}/publish", on(home.ID), object{}, "document.published Home")
	address := "https://" + secret + ".example.com/{token}"
	for _, c := range []struct {
		route string
		body  object
		want  string
	}{
		{"PUT /api/v1/settings", object{"enabledTypes": []string{"page"}}, p.named("project.updated", `{"fields":["enabledTypes"]}`)},
		{"PUT /api/v1/settings/home", object{"documentId": home.ID}, p.named("project.updated", `{"fields":["homePage"]}`)},
		{"PUT /api/v1/settings/documents", object{"defaultType": "page"}, p.named("project.updated", `{"fields":["defaultType"]}`)},
		{"PUT /api/v1/settings/time-zone", object{"timeZone": "Europe/Copenhagen"}, p.named("project.updated", `{"fields":["timeZone"]}`)},
		{"PUT /api/v1/settings/locales", object{"locales": []string{"da", "en"}}, p.named("project.languages_changed", `{"count":2}`)},
		{"PUT /api/v1/settings/languages", object{"locales": []string{"da", "en", "de"}, "defaultLocale": "da"}, p.named("project.languages_changed", `{"count":3}`)},
		{"PUT /api/v1/settings/media", object{"maxBytes": 1 << 20, "allowedTypes": []string{"image/png"}, "requireAlt": true}, p.named("project.media_rules_changed", "")},
		{"PUT /api/v1/settings/preview", object{"previewUrl": address}, p.named("project.preview_addresses_set", `{"count":1}`)},
		{"PUT /api/v1/settings/preview-addresses", object{"addresses": []object{{"name": secret, "url": address}, {"name": secret + "2", "url": address + "/2"}}}, p.named("project.preview_addresses_set", `{"count":2}`)},
		{"PUT /api/v1/settings/approval", object{"required": true}, p.named("project.approval_required_set", `{"required":true}`)},
	} {
		p.make(true, c.route, nil, c.body, c.want)
		p.same(c.route, nil, c.body)
	}
	p.make(true, "GET /api/v1/activity.csv", nil, nil, p.named("activity.exported", ""))
}

func (p *project) keys() {
	k := p.make(true, "POST /api/v1/api-keys", nil, object{"name": "Site", "role": "viewer"}, "apikey.created Site")
	p.make(true, "DELETE /api/v1/api-keys/{id}", on(k.ID), nil, "apikey.revoked Site")
}

func (p *project) webhooks() {
	hook := object{"name": "Build", "url": "https://" + secret + ".example.com/hook", "events": []string{"published"}}
	at := on(p.make(true, "POST /api/v1/webhooks", nil, with(hook, object{"secret": secret + "-a-long-enough-secret-1", "headerName": "X-Token", "headerValue": secret}), "webhook.created Build").ID)
	p.same("PUT /api/v1/webhooks/{id}", at, with(hook, object{"headerName": "X-Token"}))
	p.make(true, "PUT /api/v1/webhooks/{id}", at, with(hook, object{"name": "Builds", "secret": secret + "-a-long-enough-secret-2"}), "webhook.updated Builds", "webhook.secret_renewed Builds")
	p.make(true, "POST /api/v1/webhooks/{id}/secret", at, object{}, "webhook.secret_renewed Builds")
	p.make(true, "PUT /api/v1/webhooks/{id}", at, with(hook, object{"name": "Builds", "bodyMode": "empty", "secret": ""}), "webhook.updated Builds")
	p.make(true, "POST /api/v1/webhooks/{id}/run", at, object{}, "webhook.run Builds")
	p.make(true, "DELETE /api/v1/webhooks/{id}", at, nil, "webhook.deleted Builds")

	at = on(p.make(true, "POST /api/v1/webhooks", nil, hook, "webhook.created Build").ID)
	p.make(true, "PUT /api/v1/settings/approval", nil, object{"required": false}, p.named("project.approval_required_set", `{"required":false}`))
	news := testfake.Album(4).Title
	page := p.page("news", news).ID
	p.make(false, "POST /api/v1/documents/{id}/publish", on(page), object{}, "document.published "+news)
	p.FailCalls()
	p.Expect("a call that failed for the last time", activity.Actor{Kind: activity.BySystem}, Entries{p.ID: {`webhook.failed Build {"count":1,"pages":["` + page.String() + `"],"status":500}`}})
	p.make(true, "POST /api/v1/webhooks/{id}/retry", at, object{}, "webhook.retried Build")
	p.make(true, "DELETE /api/v1/webhooks/{id}", at, nil, "webhook.deleted Build")
}
