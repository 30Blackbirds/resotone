package mcpserver

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/30blackbirds/resotone/internal/schema/fixture"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/auth"
	"github.com/30blackbirds/resotone/internal/content"
	"github.com/30blackbirds/resotone/internal/delivery"
	"github.com/30blackbirds/resotone/internal/httpapi"
	"github.com/30blackbirds/resotone/internal/media"
	"github.com/30blackbirds/resotone/internal/schema"
	"github.com/30blackbirds/resotone/internal/users"
)

var update = flag.Bool("update", false, "rewrite testdata/tools.golden.json")

var tenant = uuid.MustParse("11111111-1111-1111-1111-111111111111")

// env is the real HTTP API (memory stores, real routers and auth) behind an
// httptest server, and an MCP server pointed at it.
type env struct {
	ts          *httptest.Server
	keys        *users.MemoryStore
	deliveryKey string // a published key of tenant
	uploadDir   string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	reg, err := fixture.Registry()
	if err != nil {
		t.Fatal(err)
	}
	store := content.NewMemoryStore()
	keys := users.NewMemoryStore()
	mediaSvc := media.NewService(media.NewMemoryStore(), media.NewMemoryBackend(), media.NewURLBuilder("https://cdn.test"))
	api := httpapi.NewRouter(httpapi.Deps{Store: store, Schemas: schema.Static{R: reg}, Media: mediaSvc, Keys: keys})
	del := delivery.NewRouter(delivery.Deps{Store: store, Schemas: schema.Static{R: reg}, Keys: keys})
	mux := http.NewServeMux()
	mux.Handle("/api/", api)
	mux.Handle("/delivery/", del)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	_, deliveryKey, err := keys.CreateKey(t.Context(), tenant, users.NewAPIKey{Name: "mcp", Access: auth.DeliveryPublished})
	if err != nil {
		t.Fatal(err)
	}
	return &env{ts: ts, keys: keys, deliveryKey: deliveryKey, uploadDir: t.TempDir()}
}

func (e *env) key(t *testing.T, role auth.Role) string {
	t.Helper()
	_, secret, err := e.keys.CreateKey(context.Background(), tenant, users.NewAPIKey{Name: "test", Role: role})
	if err != nil {
		t.Fatal(err)
	}
	return secret
}

func (e *env) server(t *testing.T, apiKey string, delivered bool) *Server {
	t.Helper()
	cfg := Config{BaseURL: e.ts.URL, APIKey: apiKey, UploadDir: e.uploadDir, Version: "test"}
	if delivered {
		cfg.DeliveryToken, cfg.Tenant = e.deliveryKey, tenant.String()
	}
	c, err := NewClient(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return New(c, nil)
}

// result is what tools/call returned.
type result struct {
	Text    string
	IsError bool
}

func (r result) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(r.Text), &m); err != nil {
		t.Fatalf("result is not a JSON object: %q", r.Text)
	}
	return m
}

func call(t *testing.T, s *Server, tool string, args any) result {
	t.Helper()
	params, _ := json.Marshal(map[string]any{"name": tool, "arguments": args})
	line, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": json.RawMessage(params)})
	resp := s.handleLine(context.Background(), line)
	if resp == nil || resp.Error != nil {
		t.Fatalf("tools/call %s: %+v", tool, resp)
	}
	b, _ := json.Marshal(resp.Result)
	var out struct {
		Content []struct{ Text string } `json:"content"`
		IsError bool                    `json:"isError"`
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Content) != 1 {
		t.Fatalf("bad tool result: %s", b)
	}
	return result{Text: out.Content[0].Text, IsError: out.IsError}
}

func ok(t *testing.T, r result) result {
	t.Helper()
	if r.IsError {
		t.Fatalf("tool error: %s", r.Text)
	}
	return r
}

func TestToolListMatchesGolden(t *testing.T) {
	c, err := NewClient(Config{BaseURL: "http://localhost:1", APIKey: "rsk_fake"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.MarshalIndent(Listing(Tools(c)), "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	got = append(got, '\n')
	path := filepath.Join("testdata", "tools.golden.json")
	if *update {
		if err := os.MkdirAll("testdata", 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, got, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path) // #nosec G304 -- fixed test path
	if err != nil {
		t.Fatalf("read golden: %v (run with -update to create it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("the tool list changed; names and argument schemas are a contract with agents.\nIf intended, run: go test ./internal/mcpserver -run TestToolListMatchesGolden -update")
	}
}

func TestToolNamesAreTheAgreedSet(t *testing.T) {
	c, _ := NewClient(Config{BaseURL: "http://localhost:1", APIKey: "rsk_fake"})
	var names []string
	for _, tl := range Tools(c) {
		names = append(names, tl.Name)
		if len(tl.Description) < 40 {
			t.Errorf("%s: the description is too short to guide an agent", tl.Name)
		}
		if tl.InputSchema["type"] != "object" || tl.InputSchema["additionalProperties"] != false {
			t.Errorf("%s: schema must be a closed object", tl.Name)
		}
	}
	want := "schema_get query get count create patch_fields array_insert array_patch publish unpublish delete upload_asset"
	if strings.Join(names, " ") != want {
		t.Errorf("tools = %v", names)
	}
}

func TestProtocol(t *testing.T) {
	e := newEnv(t)
	s := e.server(t, "rsk_fake", false)
	var out bytes.Buffer
	in := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"nope"}`,
		`not json`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope"}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/list"}`,
	}, "\n") + "\n"
	if err := s.Serve(context.Background(), strings.NewReader(in), &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 6 { // the notification gets no answer
		t.Fatalf("got %d answers, want 6:\n%s", len(lines), out.String())
	}
	for i, want := range []string{`"protocolVersion":"2024-11-05"`, `"result":{}`, `-32601`, `-32700`, `-32602`, `"name":"schema_get"`} {
		if !strings.Contains(lines[i], want) {
			t.Errorf("answer %d lacks %s: %s", i, want, lines[i])
		}
	}
	if !strings.Contains(lines[0], `"version":"test"`) {
		t.Errorf("initialize lacks the server version: %s", lines[0])
	}
	if !strings.Contains(lines[0], "Edits to a published document are live at once and need the publisher role") {
		t.Errorf("the instructions do not say who may edit a published document: %s", lines[0])
	}
}

func TestWorkflowAgainstRealAPI(t *testing.T) {
	e := newEnv(t)
	editor := e.server(t, e.key(t, auth.RoleEditor), true)
	publisher := e.server(t, e.key(t, auth.RolePublisher), true)
	var seen strings.Builder

	// schema
	r := ok(t, call(t, editor, "schema_get", map[string]any{}))
	seen.WriteString(r.Text)
	if !strings.Contains(r.Text, `"docTypes"`) {
		t.Errorf("schema_get all: %.200s", r.Text)
	}
	r = ok(t, call(t, editor, "schema_get", map[string]any{"type": "post"}))
	if !strings.Contains(r.Text, `"excerpt"`) {
		t.Errorf("schema_get post: %.200s", r.Text)
	}

	// create a draft; found by slug before it is published
	r = ok(t, call(t, editor, "create", map[string]any{
		"type": "post", "title": "Hello", "slug": "hello",
		"body": map[string]any{"author": "ada", "category": "news"},
	}))
	doc := r.json(t)
	id, _ := doc["id"].(string)
	if doc["status"] != "draft" || id == "" {
		t.Fatalf("create: %s", r.Text)
	}
	r = ok(t, call(t, editor, "get", map[string]any{"type": "post", "slug": "hello"}))
	if r.json(t)["id"] != id {
		t.Errorf("get by slug did not find the draft: %s", r.Text)
	}
	if got := ok(t, call(t, editor, "get", map[string]any{"id": id})).json(t)["id"]; got != id {
		t.Errorf("get by id: %v", got)
	}

	// patch one key inside a nested object with ifVersion; a second patch on
	// the old version is a 409 with a hint
	version := int(doc["version"].(float64))
	r = ok(t, call(t, editor, "patch_fields", map[string]any{
		"id": id, "ifVersion": version, "set": map[string]any{"excerpt.da": "Hej", "author": "grace"},
	}))
	if !strings.Contains(r.Text, `"da":"Hej"`) {
		t.Errorf("patch_fields: %s", r.Text)
	}
	r = call(t, editor, "patch_fields", map[string]any{
		"id": id, "ifVersion": version, "set": map[string]any{"excerpt.en": "Hi"},
	}).asExpectedError(t)
	for _, want := range []string{"409", "Read it again with get"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("conflict message lacks %q: %s", want, r.Text)
		}
	}
	r = ok(t, call(t, editor, "patch_fields", map[string]any{"id": id, "set": map[string]any{"excerpt.en": "Hi"}}))
	if !strings.Contains(r.Text, `"da":"Hej"`) || !strings.Contains(r.Text, `"en":"Hi"`) {
		t.Errorf("a second key must be set beside the first: %s", r.Text)
	}

	// an editor cannot publish: 403 with the role hint
	r = call(t, editor, "publish", map[string]any{"id": id}).asExpectedError(t)
	if !strings.Contains(r.Text, "403") || !strings.Contains(r.Text, "role is too low") {
		t.Errorf("publish by editor: %s", r.Text)
	}
	ok(t, call(t, publisher, "publish", map[string]any{"id": id}))

	// published reads
	r = ok(t, call(t, editor, "query", map[string]any{
		"type": "post", "filter": `author == "grace" and category in ["news","blog"]`,
		"sort": []string{"-publishedAt", "title"}, "fields": []string{"title", "author"},
	}))
	if m := r.json(t); m["total"] != float64(1) || !strings.Contains(r.Text, `"grace"`) {
		t.Errorf("query: %s", r.Text)
	}
	r = ok(t, call(t, editor, "count", map[string]any{"type": "post", "filter": `author == "nobody"`}))
	if r.json(t)["total"] != float64(0) {
		t.Errorf("count: %s", r.Text)
	}
	r = call(t, editor, "query", map[string]any{"type": "post", "filter": "bogusField == 1"}).asExpectedError(t)
	if !strings.Contains(r.Text, "400") {
		t.Errorf("bad filter must be a tool error: %s", r.Text)
	}

	// unpublish: gone from delivery, still a draft with the same content
	r = ok(t, call(t, publisher, "unpublish", map[string]any{"id": id}))
	if r.json(t)["status"] != "draft" || !strings.Contains(r.Text, `"grace"`) {
		t.Errorf("unpublish: %s", r.Text)
	}
	r = ok(t, call(t, editor, "count", map[string]any{"type": "post"}))
	if r.json(t)["total"] != float64(0) {
		t.Errorf("unpublished document still counted: %s", r.Text)
	}
	r = ok(t, call(t, editor, "query", map[string]any{"type": "post", "scope": "all", "status": "draft"}))
	if r.json(t)["total"] != float64(1) {
		t.Errorf("scope all: %s", r.Text)
	}

	// delete
	r = ok(t, call(t, publisher, "delete", map[string]any{"id": id}))
	if !strings.Contains(r.Text, "deletedAt") {
		t.Errorf("delete: %s", r.Text)
	}
	r = call(t, editor, "patch_fields", map[string]any{"id": id, "set": map[string]any{"author": "x"}}).asExpectedError(t)
	if !strings.Contains(r.Text, "409") {
		t.Errorf("patch of a binned document: %s", r.Text)
	}

	// no secret ever appears in any output
	for _, s := range []string{seen.String()} {
		if strings.Contains(s, "rsk_") || strings.Contains(s, e.deliveryKey) {
			t.Error("a credential leaked into a tool result")
		}
	}
}

func (r result) asExpectedError(t *testing.T) result {
	t.Helper()
	if !r.IsError {
		t.Fatalf("expected a tool error, got: %s", r.Text)
	}
	return result{Text: r.Text}
}

func TestArraysAddressedByKey(t *testing.T) {
	e := newEnv(t)
	s := e.server(t, e.key(t, auth.RoleEditor), true)
	mod := uuid.NewString()
	id := ok(t, call(t, s, "create", map[string]any{"type": "course", "title": "C", "slug": "c"})).json(t)["id"].(string)

	r := ok(t, call(t, s, "array_insert", map[string]any{"id": id, "path": "modules", "value": map[string]any{"module": mod}}))
	out := r.json(t)
	key, _ := out["insertedKey"].(string)
	if len(key) != 12 {
		t.Fatalf("a generated _key was expected: %s", r.Text)
	}
	mod2 := uuid.NewString()
	ok(t, call(t, s, "array_insert", map[string]any{"id": id, "path": "modules", "value": map[string]any{"module": mod2, "_key": "second"}, "after": key}))
	ok(t, call(t, s, "array_insert", map[string]any{"id": id, "path": "modules", "value": map[string]any{"module": uuid.NewString()}, "position": "start"}))

	// replace one item, then change a single key inside another with patch_fields
	mod3 := uuid.NewString()
	r = ok(t, call(t, s, "array_patch", map[string]any{"id": id, "path": "modules", "key": key, "action": "set", "value": map[string]any{"module": mod3}}))
	if !strings.Contains(r.Text, mod3) || strings.Contains(r.Text, mod+`"`) {
		t.Errorf("array_patch set: %s", r.Text)
	}
	r = ok(t, call(t, s, "array_patch", map[string]any{"id": id, "path": "modules", "key": "second", "action": "remove"}))
	if strings.Contains(r.Text, mod2) || !strings.Contains(r.Text, mod3) {
		t.Errorf("array_patch remove: %s", r.Text)
	}
	r = call(t, s, "array_patch", map[string]any{"id": id, "path": "modules", "key": "gone", "action": "remove"}).asExpectedError(t)
	if !strings.Contains(r.Text, "400") || !strings.Contains(r.Text, "_key") {
		t.Errorf("unknown key: %s", r.Text)
	}
}

func TestArgumentErrorsAreToolErrors(t *testing.T) {
	e := newEnv(t)
	s := e.server(t, e.key(t, auth.RoleEditor), false)
	cases := []struct {
		tool string
		args any
		want string
	}{
		{"get", map[string]any{}, "give id"},
		{"get", map[string]any{"id": "x"}, "not a document id"},
		{"get", map[string]any{"id": uuid.NewString(), "slug": "a"}, "id alone"},
		{"get", map[string]any{"type": "post", "slug": "Bad Slug"}, "not a slug"},
		{"get", map[string]any{"type": "post", "slug": "a//b"}, "not a slug"},
		{"get", map[string]any{"type": "post", "slug": "/a"}, "not a slug"},
		{"query", map[string]any{"type": "../x"}, "not a content type"},
		{"query", map[string]any{"type": "post"}, "RESOTONE_DELIVERY_TOKEN"},
		{"query", map[string]any{"type": "post", "scope": "all", "filter": "a == 1"}, "scope \"published\""},
		{"query", map[string]any{"type": "post", "status": "draft"}, "scope \"all\""},
		{"query", map[string]any{"type": "post", "bogus": 1}, "unknown field"},
		{"count", map[string]any{"type": "post"}, "RESOTONE_DELIVERY_TOKEN"},
		{"create", map[string]any{"type": "post"}, "title is required"},
		{"create", map[string]any{"type": "post", "title": "t", "slug": "A B"}, "not a slug"},
		{"patch_fields", map[string]any{"id": uuid.NewString()}, "give set, unset or title"},
		{"array_patch", map[string]any{"id": uuid.NewString(), "path": "a", "key": "k", "action": "set"}, "needs value"},
		{"array_patch", map[string]any{"id": uuid.NewString(), "path": "a", "key": "k", "action": "remove", "value": 1}, "takes no value"},
		{"array_patch", map[string]any{"id": uuid.NewString(), "path": "a", "key": "k[1]", "action": "remove"}, "not a _key"},
		{"array_insert", map[string]any{"id": uuid.NewString(), "path": "a"}, "value is required"},
		{"publish", map[string]any{"id": "nope"}, "not a document id"},
	}
	for _, c := range cases {
		r := call(t, s, c.tool, c.args)
		if !r.IsError || !strings.Contains(r.Text, c.want) {
			t.Errorf("%s %v: got error=%v %q, want %q", c.tool, c.args, r.IsError, r.Text, c.want)
		}
	}
}

func TestBadKeyIs401AndNeverEchoed(t *testing.T) {
	e := newEnv(t)
	bad := "rsk_" + strings.Repeat("a", 40)
	s := e.server(t, bad, false)
	r := call(t, s, "schema_get", map[string]any{})
	if !r.IsError || !strings.Contains(r.Text, "401") || !strings.Contains(r.Text, "Do not retry") {
		t.Errorf("bad key: %s", r.Text)
	}
	if strings.Contains(r.Text, bad) {
		t.Error("the key was echoed")
	}
	// The fake server below echoes the key in its error text: it must be redacted.
	echo := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom ` + r.Header.Get("Authorization") + `"}`))
	}))
	defer echo.Close()
	c, _ := NewClient(Config{BaseURL: echo.URL, APIKey: "rsk_secretvalue"})
	res := call(t, New(c, nil), "schema_get", map[string]any{})
	if strings.Contains(res.Text, "rsk_secretvalue") || !strings.Contains(res.Text, "[redacted]") {
		t.Errorf("redaction: %s", res.Text)
	}
}

func TestUploadAsset(t *testing.T) {
	e := newEnv(t)
	s := e.server(t, e.key(t, auth.RoleEditor), false)
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.uploadDir, "dot.png"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "secret.png")
	if err := os.WriteFile(outside, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	r := ok(t, call(t, s, "upload_asset", map[string]any{"path": "dot.png"}))
	if m := r.json(t); m["id"] == nil || m["url"] == nil {
		t.Errorf("upload: %s", r.Text)
	}
	ok(t, call(t, s, "upload_asset", map[string]any{"path": filepath.Join(e.uploadDir, "dot.png")}))

	for _, p := range []string{"../" + filepath.Base(outside), outside, "missing.png", "."} {
		if r := call(t, s, "upload_asset", map[string]any{"path": p}); !r.IsError {
			t.Errorf("path %q must be refused", p)
		}
	}
	// a symlink out of the directory is refused
	if err := os.Symlink(outside, filepath.Join(e.uploadDir, "link.png")); err == nil {
		if r := call(t, s, "upload_asset", map[string]any{"path": "link.png"}); !r.IsError {
			t.Error("a symlink out of the upload directory must be refused")
		}
	}
	// a file the API refuses by content is a clear tool error
	if err := os.WriteFile(filepath.Join(e.uploadDir, "x.png"), []byte("MZ not an image"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := call(t, s, "upload_asset", map[string]any{"path": "x.png"}); !r.IsError || !strings.Contains(r.Text, "415") {
		t.Errorf("unsupported type: %s", r.Text)
	}
	// off without a directory
	c, _ := NewClient(Config{BaseURL: e.ts.URL, APIKey: "rsk_fake"})
	if r := call(t, New(c, nil), "upload_asset", map[string]any{"path": "dot.png"}); !r.IsError || !strings.Contains(r.Text, "RESOTONE_UPLOAD_DIR") {
		t.Errorf("without a dir: %s", r.Text)
	}
}

func TestClientConfig(t *testing.T) {
	for _, c := range []struct {
		cfg  Config
		want string
	}{
		{Config{BaseURL: "https://cms.example.com"}, "RESOTONE_API_KEY"},
		{Config{BaseURL: "", APIKey: "k"}, "RESOTONE_URL"},
		{Config{BaseURL: "ftp://x", APIKey: "k"}, "RESOTONE_URL"},
		{Config{BaseURL: "http://cms.example.com", APIKey: "k"}, "https"},
		{Config{BaseURL: "https://u:p@cms.example.com", APIKey: "k"}, "credentials"},
		{Config{BaseURL: "https://cms.example.com?a=1", APIKey: "k"}, "credentials"},
	} {
		if _, err := NewClient(c.cfg); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%+v: err = %v, want %q", c.cfg, err, c.want)
		}
	}
	for _, u := range []string{"https://cms.example.com/", "http://localhost:3000", "http://127.0.0.1:3000", "http://[::1]:3000"} {
		if _, err := NewClient(Config{BaseURL: u, APIKey: "k"}); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

func TestRateLimitIsRetriedOnce(t *testing.T) {
	var n atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if n.Add(1) == 1 {
			w.Header().Set("Retry-After", "0")
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"docTypes":[]}`))
	}))
	defer ts.Close()
	c, _ := NewClient(Config{BaseURL: ts.URL, APIKey: "k"})
	ok(t, call(t, New(c, nil), "schema_get", map[string]any{}))
	if n.Load() != 2 {
		t.Errorf("requests = %d, want 2", n.Load())
	}

	n.Store(-100) // always 429 after the first: a second 429 is reported, not looped
	ts2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer ts2.Close()
	c2, _ := NewClient(Config{BaseURL: ts2.URL, APIKey: "k"})
	if r := call(t, New(c2, nil), "schema_get", map[string]any{}); !r.IsError || !strings.Contains(r.Text, "429") {
		t.Errorf("429: %s", r.Text)
	}
}

func TestRequestShapes(t *testing.T) {
	type seen struct{ method, path, query, auth, scope, body string }
	var got seen
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := new(bytes.Buffer)
		_, _ = b.ReadFrom(r.Body)
		got = seen{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, r.Header.Get("Authorization"), r.Header.Get("X-Scope-OrgID"), b.String()}
		_, _ = w.Write([]byte(`{"items":[],"total":7}`))
	}))
	defer ts.Close()
	c, _ := NewClient(Config{BaseURL: ts.URL, APIKey: "rsk_k", DeliveryToken: "dt", Tenant: "t1"})
	s := New(c, nil)

	ok(t, call(t, s, "query", map[string]any{
		"type": "post", "filter": `a == "x"`, "sort": []string{"-a", "b:nullsfirst"}, "limit": 5, "offset": 10,
		"expand": []string{"category"}, "locale": "da",
	}))
	if got.path != "/delivery/v1/post" || got.auth != "Bearer dt" || got.scope != "t1" {
		t.Errorf("query: %+v", got)
	}
	for _, want := range []string{"filter=a+%3D%3D+%22x%22", "sort=-a%2Cb%3Anullsfirst", "limit=5", "offset=10", "fields=%2A", "expand=category", "total=true", "locale=da"} {
		if !strings.Contains(got.query, want) {
			t.Errorf("query string lacks %s: %s", want, got.query)
		}
	}
	ok(t, call(t, s, "count", map[string]any{"type": "post"}))
	if !strings.Contains(got.query, "limit=1") || !strings.Contains(got.query, "total=true") {
		t.Errorf("count: %+v", got)
	}
	ok(t, call(t, s, "patch_fields", map[string]any{
		"id": "11111111-1111-1111-1111-111111111111", "ifVersion": 3, "title": "T",
		"set": map[string]any{"b.x": 1, "a": "z"}, "unset": []string{"c"},
	}))
	if got.method != "PATCH" || got.auth != "Bearer rsk_k" || got.scope != "" {
		t.Errorf("patch: %+v", got)
	}
	want := `{"ifVersion":3,"ops":[{"op":"set","path":"a","value":"z"},{"op":"set","path":"b.x","value":1},{"op":"unset","path":"c"}],"title":"T"}`
	if got.body != want {
		t.Errorf("patch body\n got %s\nwant %s", got.body, want)
	}
	// A page in a folder: the slug is the whole address.
	ok(t, call(t, s, "get", map[string]any{"type": "post", "slug": "releases/midnat-havn"}))
	if got.path != "/api/v1/content/post/releases/midnat-havn" {
		t.Errorf("get by slug: %+v", got)
	}
	ok(t, call(t, s, "create", map[string]any{"type": "post", "title": "T", "slug": "releases/midnat-havn"}))
	if !strings.Contains(got.body, `"slug":"releases/midnat-havn"`) {
		t.Errorf("create: %s", got.body)
	}
	ok(t, call(t, s, "unpublish", map[string]any{"id": "11111111-1111-1111-1111-111111111111"}))
	if got.method != "POST" || !strings.HasSuffix(got.path, "/unpublish") {
		t.Errorf("unpublish: %+v", got)
	}
}

func TestWithKey(t *testing.T) {
	v, k, err := withKey(json.RawMessage(`{"a":1}`))
	if err != nil || k == "" || !strings.Contains(string(v), `"_key":"`+k+`"`) {
		t.Errorf("withKey object: %s %q %v", v, k, err)
	}
	if v, k, _ := withKey(json.RawMessage(`{"_key":"mine"}`)); k != "mine" || string(v) != `{"_key":"mine"}` {
		t.Errorf("an existing _key must be kept: %s %q", v, k)
	}
	if v, k, _ := withKey(json.RawMessage(`"plain"`)); k != "" || string(v) != `"plain"` {
		t.Errorf("a plain value is untouched: %s %q", v, k)
	}
	if _, _, err := withKey(nil); err == nil {
		t.Error("an empty value must be refused")
	}
}

func TestResultIsTruncated(t *testing.T) {
	big := strings.Repeat("x", maxResult+10)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"v":"` + big + `"}`))
	}))
	defer ts.Close()
	c, _ := NewClient(Config{BaseURL: ts.URL, APIKey: "k"})
	r := ok(t, call(t, New(c, nil), "schema_get", map[string]any{}))
	if !strings.Contains(r.Text, "truncated") || len(r.Text) > maxResult+200 {
		t.Errorf("len %d", len(r.Text))
	}
}
