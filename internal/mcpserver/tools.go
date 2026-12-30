package mcpserver

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// Tool is one MCP tool: its name, what an agent is told about it, the JSON
// Schema of its arguments, and the function that runs it.
type Tool struct {
	Name        string
	Description string
	InputSchema map[string]any
	// ReadOnly tools never change content. It becomes the readOnlyHint
	// annotation; the API's own role check is what actually enforces it.
	ReadOnly    bool
	Destructive bool
	Handler     func(ctx context.Context, args json.RawMessage) (any, error)
}

func (t Tool) listing() map[string]any {
	return map[string]any{
		"name":        t.Name,
		"description": t.Description,
		"inputSchema": t.InputSchema,
		"annotations": map[string]any{
			"readOnlyHint":    t.ReadOnly,
			"destructiveHint": t.Destructive,
			"openWorldHint":   false,
		},
	}
}

// Listing is the tools/list payload, for tests and docs.
func Listing(tools []Tool) []map[string]any {
	out := make([]map[string]any, len(tools))
	for i, t := range tools {
		out[i] = t.listing()
	}
	return out
}

// usageError is a call the agent got wrong: reported with its text, no hint.
type usageError struct{ msg string }

func (e *usageError) Error() string { return e.msg }

func usagef(format string, a ...any) error { return &usageError{fmt.Sprintf(format, a...)} }

// explain turns an error into the text an agent reads: what happened, and what
// to do about it.
func explain(err error) string {
	var ue *usageError
	if errors.As(err, &ue) {
		return "invalid arguments: " + ue.msg
	}
	var ae *APIError
	if !errors.As(err, &ae) {
		return "request failed: " + err.Error()
	}
	hint := ""
	switch ae.Status {
	case http.StatusUnauthorized:
		hint = " The API key is missing, wrong, revoked or expired; ask the operator for a new one. Do not retry."
	case http.StatusForbidden:
		hint = " This key's role is too low for the action (editor can create and edit, publisher can also publish, unpublish and delete), or the content type is disabled for the tenant. Do not retry."
	case http.StatusConflict:
		hint = " Conflict: the document changed since the version you hold, or is in the bin, or the slug is taken. Read it again with get, then redo the change on the current version. If the message says the page must be approved, do not retry: a person must approve it in Studio."
	case http.StatusNotFound:
		hint = " Nothing with that id, slug or type exists for this tenant."
	case http.StatusTooManyRequests:
		hint = " Rate limited. Wait before trying again and send fewer requests."
	case http.StatusBadRequest:
		hint = " The request was refused as invalid; the message names the problem."
	}
	return fmt.Sprintf("Resotone answered %d: %s.%s", ae.Status, strings.TrimRight(ae.Message, ". "), hint)
}

// ---- JSON Schema helpers -------------------------------------------------

type props = map[string]any

func object(p props, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": p, "additionalProperties": false}
	if len(required) > 0 {
		sort.Strings(required)
		s["required"] = required
	}
	return s
}

func str(desc string) props { return props{"type": "string", "description": desc} }

func strEnum(desc string, vals ...string) props {
	return props{"type": "string", "description": desc, "enum": vals}
}

func integer(desc string, min, max int) props {
	p := props{"type": "integer", "description": desc, "minimum": min}
	if max > 0 {
		p["maximum"] = max
	}
	return p
}

func boolean(desc string) props { return props{"type": "boolean", "description": desc} }

func strList(desc string) props {
	return props{"type": "array", "items": props{"type": "string"}, "description": desc}
}

var anyValue = props{"description": "Any JSON value."}

func withDesc(p props, desc string) props {
	c := props{}
	for k, v := range p {
		c[k] = v
	}
	c["description"] = desc
	return c
}

// ---- argument checks -----------------------------------------------------

var (
	typeRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]{0,63}$`)
	// slugRe is the form of a slug; which letters a project allows is the
	// server's to say.
	slugRe = regexp.MustCompile(`^[\p{Ll}\p{Lo}\p{M}\p{Nd}_]+([-/][\p{Ll}\p{Lo}\p{M}\p{Nd}_]+)*$`)
)

func decode(raw json.RawMessage, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return usagef("%s", strings.TrimPrefix(err.Error(), "json: "))
	}
	return nil
}

func checkType(t string) error {
	if !typeRe.MatchString(t) {
		return usagef("type %q is not a content type name; call schema_get to list them", t)
	}
	return nil
}

func checkID(id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return usagef("id %q is not a document id (a UUID); find it with query or get", id)
	}
	return nil
}

func ptr[T any](v T) *T { return &v }

// ---- the tools -----------------------------------------------------------

// Tools returns every tool, in the order they are listed. Names and argument
// schemas are a contract with agents: a golden test fails if they change.
func Tools(c *Client) []Tool {
	return []Tool{
		schemaGetTool(c), queryTool(c), getTool(c), countTool(c),
		createTool(c), patchFieldsTool(c), arrayInsertTool(c), arrayPatchTool(c),
		publishTool(c), unpublishTool(c), deleteTool(c), uploadAssetTool(c),
	}
}

func schemaGetTool(c *Client) Tool {
	type in struct {
		Type string `json:"type"`
	}
	return Tool{
		Name: "schema_get",
		Description: "Describe the content types of this Resotone site: fields and their kinds, required fields, enum options, " +
			"which fields reference which type, array item shapes, and which types are singletons (one document at a fixed slug). " +
			"Call this first, before querying or writing, so field names and kinds are right. " +
			"Give `type` for one type, omit it for all.",
		InputSchema: object(props{"type": str("A content type name, e.g. post. Omit to get every type.")}),
		ReadOnly:    true,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			path := "/api/v1/schema"
			if a.Type != "" {
				if err := checkType(a.Type); err != nil {
					return nil, err
				}
				path += "/" + url.PathEscape(a.Type)
			}
			b, err := c.getJSON(ctx, asKey, path, nil)
			return json.RawMessage(b), err
		},
	}
}

const filterHelp = "Filter expression, e.g. `lang == \"da\" and category.slug == \"news\"`. Operators: == != < <= > >=, " +
	"`in [\"a\",\"b\"]`, `not in [...]`, `prefix \"x\"`, `contains \"x\"`, `defined`, `not defined`, `== null`, and `and`, `or`, `not`, parentheses. " +
	"Fields: the type's fields, id, slug, title, publishedAt, updatedAt, createdAt; through a reference (`category.slug`) or an array (`links.label`)."

type listArgs struct {
	Type   string   `json:"type"`
	Filter string   `json:"filter"`
	Sort   []string `json:"sort"`
	Limit  *int     `json:"limit"`
	Offset int      `json:"offset"`
	Fields []string `json:"fields"`
	Expand []string `json:"expand"`
	Locale string   `json:"locale"`
	Total  *bool    `json:"total"`
	Scope  string   `json:"scope"`
	Status string   `json:"status"`
}

func queryTool(c *Client) Tool {
	return Tool{
		Name: "query",
		Description: "List documents of one content type, with filter, multi-field sort, paging, field selection and reference expansion. " +
			"By default it reads PUBLISHED documents (what the website serves) through the delivery API and needs RESOTONE_DELIVERY_TOKEN and RESOTONE_TENANT_ID. " +
			"Use scope \"all\" to list drafts and published documents alike with the editor API; that mode only filters by `status` and cannot filter, sort, expand or select fields. " +
			"Returns items and, with total, the size of the whole filtered list; a nextOffset means more follow. " +
			"Nothing is changed. " + filterHelp,
		InputSchema: object(props{
			"type":   str("Content type name, e.g. post."),
			"filter": str(filterHelp),
			"sort": strList("Sort keys, first is most significant: a field name, `-field` for descending, `field:nullsfirst` to put missing values first " +
				"(default last). At most 4. Example: [\"-order\",\"title\"]. Default: newest published first."),
			"limit":  integer("Page size, 1-200. Default 20.", 1, 200),
			"offset": integer("Skip this many documents of the filtered, sorted list. Max 100000.", 0, 100000),
			"fields": strList("Fields to return in each item, e.g. [\"title\",\"excerpt\",\"links.label\"]; [\"*\"] for whole documents. Omit for a short summary per item."),
			"expand": strList("Reference fields to replace with the referenced document, e.g. [\"category\",\"productBoxes.product.offers.shop\"]. Up to 4 references deep; implies fields [\"*\"] unless fields is given."),
			"locale": str("Language for localized fields, e.g. da."),
			"total":  boolean("Include the size of the whole filtered list. Default true."),
			"scope":  strEnum("published (default) reads what the site serves; all lists drafts too and needs no delivery token.", "published", "all"),
			"status": strEnum("Only with scope all: restrict to draft or published documents.", "draft", "published"),
		}, "type"),
		ReadOnly: true,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a listArgs
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			if err := checkType(a.Type); err != nil {
				return nil, err
			}
			if a.Scope == "all" {
				return listAll(ctx, c, a)
			}
			if a.Status != "" {
				return nil, usagef("status only applies with scope \"all\"")
			}
			q, err := a.values()
			if err != nil {
				return nil, err
			}
			total := a.Total == nil || *a.Total
			if total {
				q.Set("total", "true")
			}
			b, err := publishedGet(ctx, c, "/delivery/v1/"+url.PathEscape(a.Type), q)
			return json.RawMessage(b), err
		},
	}
}

// values maps the arguments to the delivery list's query parameters.
func (a listArgs) values() (url.Values, error) {
	q := url.Values{}
	if a.Filter != "" {
		q.Set("filter", a.Filter)
	}
	if len(a.Sort) > 0 {
		q.Set("sort", strings.Join(a.Sort, ","))
	}
	limit := 20
	if a.Limit != nil {
		limit = *a.Limit
	}
	if limit < 1 || limit > 200 {
		return nil, usagef("limit must be 1-200")
	}
	q.Set("limit", strconv.Itoa(limit))
	if a.Offset < 0 || a.Offset > 100000 {
		return nil, usagef("offset must be 0-100000")
	}
	if a.Offset > 0 {
		q.Set("offset", strconv.Itoa(a.Offset))
	}
	fields := a.Fields
	if len(fields) == 0 && len(a.Expand) > 0 {
		fields = []string{"*"}
	}
	if len(fields) > 0 {
		q.Set("fields", strings.Join(fields, ","))
	}
	if len(a.Expand) > 0 {
		q.Set("expand", strings.Join(a.Expand, ","))
	}
	if a.Locale != "" {
		q.Set("locale", a.Locale)
	}
	return q, nil
}

// publishedGet reads from the delivery API, or says what is missing.
func publishedGet(ctx context.Context, c *Client, path string, q url.Values) ([]byte, error) {
	if c.cfg.DeliveryToken == "" || c.cfg.Tenant == "" {
		return nil, usagef("published reads need RESOTONE_DELIVERY_TOKEN and RESOTONE_TENANT_ID on the MCP server; " +
			"use scope \"all\" to list documents without them")
	}
	return c.getJSON(ctx, asDelivery, path, q)
}

// summary is the part of a document a listing shows: no body.
type summary struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Slug        string          `json:"slug"`
	Title       string          `json:"title"`
	Status      string          `json:"status"`
	Version     int             `json:"version"`
	PublishedAt json.RawMessage `json:"publishedAt,omitempty"`
	UpdatedAt   json.RawMessage `json:"updatedAt,omitempty"`
}

func listAll(ctx context.Context, c *Client, a listArgs) (any, error) {
	if a.Filter != "" || len(a.Sort) > 0 || len(a.Fields) > 0 || len(a.Expand) > 0 || a.Locale != "" {
		return nil, usagef("scope \"all\" lists by type and status only; filter, sort, fields, expand and locale need scope \"published\"")
	}
	q := url.Values{"type": {a.Type}}
	if a.Status != "" {
		q.Set("status", a.Status)
	}
	b, err := c.getJSON(ctx, asKey, "/api/v1/documents", q)
	if err != nil {
		return nil, err
	}
	var in struct {
		Documents []summary `json:"documents"`
	}
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, errors.New("unexpected answer from the documents list")
	}
	limit := 20
	if a.Limit != nil {
		limit = *a.Limit
	}
	if limit < 1 || limit > 200 || a.Offset < 0 {
		return nil, usagef("limit must be 1-200 and offset 0 or more")
	}
	docs := in.Documents
	out := map[string]any{"total": len(docs)}
	start := min(a.Offset, len(docs))
	end := min(start+limit, len(docs))
	out["items"] = append([]summary{}, docs[start:end]...)
	if end < len(docs) {
		out["nextOffset"] = end
	}
	return out, nil
}

func countTool(c *Client) Tool {
	return Tool{
		Name: "count",
		Description: "Count the published documents of a content type, optionally only those matching a filter. " +
			"Needs RESOTONE_DELIVERY_TOKEN and RESOTONE_TENANT_ID on the server. Nothing is changed. " + filterHelp,
		InputSchema: object(props{
			"type":   str("Content type name, e.g. post."),
			"filter": str(filterHelp),
			"locale": str("Language for localized fields, e.g. da."),
		}, "type"),
		ReadOnly: true,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a listArgs
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			if err := checkType(a.Type); err != nil {
				return nil, err
			}
			a.Limit = ptr(1)
			q, err := a.values()
			if err != nil {
				return nil, err
			}
			q.Set("total", "true")
			b, err := publishedGet(ctx, c, "/delivery/v1/"+url.PathEscape(a.Type), q)
			if err != nil {
				return nil, err
			}
			var r struct {
				Total *int `json:"total"`
			}
			if err := json.Unmarshal(b, &r); err != nil || r.Total == nil {
				return nil, errors.New("the server did not return a total")
			}
			return map[string]any{"type": a.Type, "total": *r.Total}, nil
		},
	}
}

func getTool(c *Client) Tool {
	type in struct {
		ID   string `json:"id"`
		Type string `json:"type"`
		Slug string `json:"slug"`
	}
	return Tool{
		Name: "get",
		Description: "Fetch one document with its whole body, its status (draft or published) and its version. " +
			"Three ways: by `id`; by `type` and `slug`; or by `type` alone for a singleton type (one document at a fixed slug, e.g. site settings). " +
			"Use the returned `version` as ifVersion when you patch. Drafts are included. Nothing is changed.",
		InputSchema: object(props{
			"id":   str("Document id (UUID)."),
			"type": str("Content type name. With slug, finds that document; alone, the type must be a singleton."),
			"slug": str("Document slug, the whole address: hello-world, or releases/midnat-havn for a page in a folder. Needs type."),
		}),
		ReadOnly: true,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			switch {
			case a.ID != "":
				if a.Type != "" || a.Slug != "" {
					return nil, usagef("give id alone, or type with slug, or type alone for a singleton")
				}
				if err := checkID(a.ID); err != nil {
					return nil, err
				}
				b, err := c.getJSON(ctx, asKey, "/api/v1/documents/"+a.ID, nil)
				return json.RawMessage(b), err
			case a.Type == "":
				return nil, usagef("give id, or type (with slug, or alone for a singleton)")
			}
			if err := checkType(a.Type); err != nil {
				return nil, err
			}
			if a.Slug == "" {
				b, err := c.getJSON(ctx, asKey, "/api/v1/singleton/"+url.PathEscape(a.Type), nil)
				return json.RawMessage(b), err
			}
			if !slugRe.MatchString(a.Slug) {
				return nil, usagef("slug %q is not a slug (lowercase letters, digits, underscores, single hyphens, and folders with a slash after each)", a.Slug)
			}
			return getBySlug(ctx, c, a.Type, a.Slug)
		},
	}
}

// getBySlug tries the published document first and, when there is none, looks
// for a draft with that slug, so an agent can find what it just created.
func getBySlug(ctx context.Context, c *Client, typ, slug string) (any, error) {
	b, err := c.getJSON(ctx, asKey, "/api/v1/content/"+url.PathEscape(typ)+"/"+slug, nil)
	var ae *APIError
	if err == nil || !errors.As(err, &ae) || ae.Status != http.StatusNotFound {
		return json.RawMessage(b), err
	}
	b, err = c.getJSON(ctx, asKey, "/api/v1/documents", url.Values{"type": {typ}})
	if err != nil {
		return nil, err
	}
	var list struct {
		Documents []json.RawMessage `json:"documents"`
	}
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, errors.New("unexpected answer from the documents list")
	}
	for _, d := range list.Documents {
		var s struct {
			Slug string `json:"slug"`
		}
		if json.Unmarshal(d, &s) == nil && s.Slug == slug {
			return d, nil
		}
	}
	return nil, &APIError{Status: http.StatusNotFound, Message: "not found"}
}

func createTool(c *Client) Tool {
	type in struct {
		Type  string          `json:"type"`
		Slug  string          `json:"slug"`
		Title string          `json:"title"`
		Body  json.RawMessage `json:"body"`
	}
	return Tool{
		Name: "create",
		Description: "Create a new DRAFT document of a content type. It is not visible on the website until publish is called. " +
			"`body` holds the type's fields (see schema_get); `title` and `slug` are separate arguments, not body fields. " +
			"A richtext field is Portable Text (an array of blocks), never HTML or Markdown. " +
			"A singleton type takes no slug and allows one document only. Needs the editor role. Returns the document with its id and version.",
		InputSchema: object(props{
			"type":  str("Content type name."),
			"title": str("Document title."),
			"slug":  str("Lowercase a-z, 0-9 and single hyphens; unique within the type. To put the page in a folder that exists, write its address first: releases/midnat-havn. Omit for a singleton type."),
			"body":  withDesc(props{"type": "object"}, "The type's fields as an object. Omit for an empty body."),
		}, "type", "title"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			if err := checkType(a.Type); err != nil {
				return nil, err
			}
			if a.Title == "" {
				return nil, usagef("title is required")
			}
			if a.Slug != "" && !slugRe.MatchString(a.Slug) {
				return nil, usagef("slug %q is not a slug (lowercase letters, digits, underscores, single hyphens, and folders with a slash after each)", a.Slug)
			}
			body := map[string]any{"type": a.Type, "title": a.Title}
			if a.Slug != "" {
				body["slug"] = a.Slug
			}
			if len(a.Body) > 0 {
				body["body"] = a.Body
			}
			b, err := c.sendJSON(ctx, http.MethodPost, "/api/v1/documents", body)
			return json.RawMessage(b), err
		},
	}
}

type patchOp struct {
	Op       string          `json:"op"`
	Path     string          `json:"path"`
	Value    json.RawMessage `json:"value,omitempty"`
	Position string          `json:"position,omitempty"`
	Before   string          `json:"before,omitempty"`
	After    string          `json:"after,omitempty"`
}

func patch(ctx context.Context, c *Client, id string, ifVersion *int, title *string, ops []patchOp) (any, error) {
	if err := checkID(id); err != nil {
		return nil, err
	}
	body := map[string]any{}
	if ifVersion != nil {
		body["ifVersion"] = *ifVersion
	}
	if title != nil {
		body["title"] = *title
	}
	if len(ops) > 0 {
		body["ops"] = ops
	}
	b, err := c.sendJSON(ctx, http.MethodPatch, "/api/v1/documents/"+id, body)
	return json.RawMessage(b), err
}

const ifVersionHelp = "The `version` from get. The change is refused with a conflict if the document has changed since; omit only when a concurrent edit of the same field does not matter."

const liveNote = " Editing a published document is live on the website at once and needs the publisher role; editing a draft changes only the draft and needs the editor role. Where the project requires approval, a published document cannot be edited directly."

func patchFieldsTool(c *Client) Tool {
	type in struct {
		ID        string                     `json:"id"`
		Set       map[string]json.RawMessage `json:"set"`
		Unset     []string                   `json:"unset"`
		Title     *string                    `json:"title"`
		IfVersion *int                       `json:"ifVersion"`
	}
	return Tool{
		Name: "patch_fields",
		Description: "Change single fields of a document without replacing the rest. `set` maps a path to a new value; a path reaches into a nested object " +
			"(`headline.en`) or into one array item by its _key (`links[k3f9].label`), so one key inside an object is set while its siblings stay. " +
			"`unset` removes fields. Missing objects on the way are created. The result is validated against the type like a full replace. " +
			"A richtext field is Portable Text (an array of blocks), never HTML or Markdown." +
			liveNote + " Returns the document after the change, with its new version.",
		InputSchema: object(props{
			"id": str("Document id (UUID)."),
			"set": props{
				"type": "object", "additionalProperties": anyValue,
				"description": "Path to value, e.g. {\"headline.en\": \"Hello\", \"seo.title\": \"Hi\"}. At most 50 changes together with unset.",
			},
			"unset":     strList("Paths to remove, e.g. [\"subtitle\"]."),
			"title":     str("Replace the document title."),
			"ifVersion": integer(ifVersionHelp, 1, 0),
		}, "id"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			ops := make([]patchOp, 0, len(a.Set)+len(a.Unset))
			paths := make([]string, 0, len(a.Set))
			for p := range a.Set {
				paths = append(paths, p)
			}
			sort.Strings(paths)
			for _, p := range paths {
				ops = append(ops, patchOp{Op: "set", Path: p, Value: a.Set[p]})
			}
			for _, p := range a.Unset {
				ops = append(ops, patchOp{Op: "unset", Path: p})
			}
			if len(ops) == 0 && a.Title == nil {
				return nil, usagef("give set, unset or title")
			}
			return patch(ctx, c, a.ID, a.IfVersion, a.Title, ops)
		},
	}
}

func arrayInsertTool(c *Client) Tool {
	type in struct {
		ID        string          `json:"id"`
		Path      string          `json:"path"`
		Value     json.RawMessage `json:"value"`
		Position  string          `json:"position"`
		Before    string          `json:"before"`
		After     string          `json:"after"`
		IfVersion *int            `json:"ifVersion"`
	}
	return Tool{
		Name: "array_insert",
		Description: "Insert one item into a list field of a document, at the start, at the end (default), or before or after an existing item named by its `_key`. " +
			"An item that is an object gets a generated `_key` if it has none; the key is returned in `insertedKey` so you can address the item later with array_patch." +
			liveNote + " Returns the document after the change, with its new version.",
		InputSchema: object(props{
			"id":        str("Document id (UUID)."),
			"path":      str("The list field, e.g. links or sections.items (a nested path may pass through an item as `sections[k3f9].items`)."),
			"value":     withDesc(anyValue, "The item: an object for a list of objects, a string or number for a plain list."),
			"position":  strEnum("Where to put it when before and after are not given. Default end.", "start", "end"),
			"before":    str("Put the item before the item with this _key."),
			"after":     str("Put the item after the item with this _key."),
			"ifVersion": integer(ifVersionHelp, 1, 0),
		}, "id", "path", "value"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			value, key, err := withKey(a.Value)
			if err != nil {
				return nil, err
			}
			op := patchOp{Op: "insert", Path: a.Path, Value: value, Position: a.Position, Before: a.Before, After: a.After}
			res, err := patch(ctx, c, a.ID, a.IfVersion, nil, []patchOp{op})
			if err != nil {
				return nil, err
			}
			out := map[string]any{"document": res}
			if key != "" {
				out["insertedKey"] = key
			}
			return out, nil
		},
	}
}

// withKey adds a random _key to an object item that has none, and reports the
// key the item ends up with ("" for a value that is not an object).
func withKey(value json.RawMessage) (json.RawMessage, string, error) {
	if len(value) == 0 {
		return nil, "", usagef("value is required")
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(value, &obj) != nil || obj == nil {
		return value, "", nil
	}
	if k, ok := obj["_key"]; ok {
		var s string
		_ = json.Unmarshal(k, &s)
		return value, s, nil
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return nil, "", err
	}
	key := hex.EncodeToString(b[:])
	obj["_key"], _ = json.Marshal(key)
	out, err := json.Marshal(obj)
	return out, key, err
}

func arrayPatchTool(c *Client) Tool {
	type in struct {
		ID        string          `json:"id"`
		Path      string          `json:"path"`
		Key       string          `json:"key"`
		Action    string          `json:"action"`
		Value     json.RawMessage `json:"value"`
		IfVersion *int            `json:"ifVersion"`
	}
	return Tool{
		Name: "array_patch",
		Description: "Replace or remove ONE item of a list field, addressed by its `_key` (not by position, so it is safe when the list changes). " +
			"action `set` replaces the whole item with `value` (the item keeps its _key); to change only one key inside an item use patch_fields with a path like `links[k3f9].label`. " +
			"action `remove` deletes the item." + liveNote + " Returns the document after the change, with its new version.",
		InputSchema: object(props{
			"id":        str("Document id (UUID)."),
			"path":      str("The list field, e.g. links."),
			"key":       str("The _key of the item, as shown by get."),
			"action":    strEnum("set replaces the item, remove deletes it.", "set", "remove"),
			"value":     withDesc(props{"type": "object"}, "For set: the new item as an object."),
			"ifVersion": integer(ifVersionHelp, 1, 0),
		}, "id", "path", "key", "action"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			if a.Path == "" || a.Key == "" {
				return nil, usagef("path and key are required")
			}
			if strings.ContainsAny(a.Key, "[]. ") {
				return nil, usagef("key %q is not a _key", a.Key)
			}
			op := patchOp{Path: a.Path + "[" + a.Key + "]"}
			switch a.Action {
			case "set":
				if len(a.Value) == 0 {
					return nil, usagef("action set needs value")
				}
				op.Op, op.Value = "set", a.Value
			case "remove":
				if len(a.Value) > 0 {
					return nil, usagef("action remove takes no value")
				}
				op.Op = "remove"
			default:
				return nil, usagef("action must be set or remove")
			}
			return patch(ctx, c, a.ID, a.IfVersion, nil, []patchOp{op})
		},
	}
}

type idArgs struct {
	ID string `json:"id"`
}

func idTool(c *Client, name, desc, method, pathSuffix string, destructive bool) Tool {
	return Tool{
		Name:        name,
		Description: desc,
		InputSchema: object(props{"id": str("Document id (UUID).")}, "id"),
		Destructive: destructive,
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a idArgs
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			if err := checkID(a.ID); err != nil {
				return nil, err
			}
			b, err := c.sendJSON(ctx, method, "/api/v1/documents/"+a.ID+pathSuffix, nil)
			return json.RawMessage(b), err
		},
	}
}

func publishTool(c *Client) Tool {
	return idTool(c, "publish",
		"Publish a document: it goes LIVE on the website at once, with its current content. Publishing again after edits is not needed for a document that is already published. "+
			"Needs the publisher role, and, where the project requires it, that a person has approved the page. Returns the document with its new version.",
		http.MethodPost, "/publish", false)
}

func unpublishTool(c *Client) Tool {
	return idTool(c, "unpublish",
		"Take a published document off the website: it becomes a draft again with its content unchanged. Effective at once. "+
			"Needs the publisher role. Returns the document with its new version.",
		http.MethodPost, "/unpublish", true)
}

func deleteTool(c *Client) Tool {
	return idTool(c, "delete",
		"Move a document to the bin: it disappears from the website at once if it was published. The bin keeps it, so it can be restored in the editor, "+
			"but you cannot restore it with these tools, or delete it for good. A published document needs the publisher role, a draft the editor role. Returns the document with its deletedAt time.",
		http.MethodDelete, "", true)
}

// maxUpload is the most any installation can be set to take, so a file no
// server accepts is refused before it is read. The project's own limit is the
// server's answer.
const maxUpload = 1 << 30

func uploadAssetTool(c *Client) Tool {
	type in struct {
		Path string `json:"path"`
	}
	return Tool{
		Name: "upload_asset",
		Description: "Upload an image or other allowed file as an asset, for use in an asset field. The file is read from the directory the operator " +
			"made available to this server (RESOTONE_UPLOAD_DIR); a path outside it is refused. The server decides the file type from its bytes and refuses types it does not allow. " +
			"Needs the editor role. Returns the asset with its id (put that id in the asset field) and its url.",
		InputSchema: object(props{"path": str("File path, relative to the upload directory or absolute inside it.")}, "path"),
		Handler: func(ctx context.Context, raw json.RawMessage) (any, error) {
			var a in
			if err := decode(raw, &a); err != nil {
				return nil, err
			}
			data, name, err := readUpload(c.cfg.UploadDir, a.Path)
			if err != nil {
				return nil, err
			}
			var buf bytes.Buffer
			mw := multipart.NewWriter(&buf)
			fw, err := mw.CreateFormFile("file", name)
			if err != nil {
				return nil, err
			}
			if _, err := fw.Write(data); err != nil {
				return nil, err
			}
			if err := mw.Close(); err != nil {
				return nil, err
			}
			b, err := c.do(ctx, asKey, http.MethodPost, "/api/v1/assets", nil, buf.Bytes(), mw.FormDataContentType())
			return json.RawMessage(b), err
		},
	}
}

// readUpload reads path from inside dir. os.Root refuses a path that leaves
// dir, by ".." or by a symlink, so containment does not rest on string checks.
func readUpload(dir, path string) ([]byte, string, error) {
	if dir == "" {
		return nil, "", usagef("upload_asset is off: the operator has not set RESOTONE_UPLOAD_DIR")
	}
	if path == "" {
		return nil, "", usagef("path is required")
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, "", errors.New("the upload directory cannot be opened")
	}
	defer func() { _ = root.Close() }()
	rel := path
	if filepath.IsAbs(path) {
		abs, aerr := filepath.Abs(dir)
		if aerr != nil {
			return nil, "", aerr
		}
		r, rerr := filepath.Rel(abs, path)
		if rerr != nil {
			return nil, "", usagef("path is outside the upload directory")
		}
		rel = r
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, "", usagef("path is not a readable file inside the upload directory")
	}
	defer func() { _ = f.Close() }()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return nil, "", usagef("path is not a regular file")
	}
	if st.Size() > maxUpload {
		return nil, "", usagef("the file is larger than 1 GiB")
	}
	data, err := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if err != nil {
		return nil, "", errors.New("the file could not be read")
	}
	return data, filepath.Base(rel), nil
}
