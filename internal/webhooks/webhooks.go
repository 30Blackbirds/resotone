// Package webhooks holds a tenant's webhook targets: where Resotone is asked to
// send a request when content changes, and which changes each target wants.
//
// This package is the targets only. It has no HTTP client and sends nothing.
//
// A target is tenant-owned like every other row: the caller passes the verified
// tenant, and the Postgres store sets it as the row level security GUC. The
// signing secret and the extra header's value are write-only. They are stored
// sealed (see Sealer), never leave this package in a Target's JSON, and are
// shown as a short hint.
package webhooks

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/content"
)

// The events a target can ask for.
const (
	EventPublished   = content.EventPublished
	EventUnpublished = content.EventUnpublished
	EventDeleted     = content.EventDeleted
	EventDraftSaved  = content.EventDraftSaved
)

// draftHold is how long a saved draft waits before it is sent. Publishing is a
// save and then a publish, and a publish drops what still waits of its
// document: 'published' says it all.
const draftHold = 10 * time.Second

// hold is how long an event of this type waits before it is sent.
func hold(event string) time.Duration {
	if event == EventDraftSaved {
		return draftHold
	}
	return 0
}

// bundleWindow is how long a build hook waits after a change: all that happens
// until then is one call, since a build reads the whole site again. It is also
// the least time between two such calls.
const bundleWindow = time.Minute

// ManualEvery is the least time between two calls a person asks for.
const ManualEvery = 10 * time.Second

// Events is every event, in the order they are listed to a caller.
var Events = []string{EventPublished, EventUnpublished, EventDeleted, EventDraftSaved}

// Body modes: what the request to the target carries.
const (
	// BodyJSON sends the event as a JSON document.
	BodyJSON = "json"
	// BodyEmpty sends a POST with no body, for deploy hooks that ignore it.
	BodyEmpty = "empty"
	// BodyGitHubDispatch wraps the event as GitHub's repository_dispatch
	// endpoint requires: {"event_type": "resotone_<type>", "client_payload":
	// <the JSON payload>}.
	BodyGitHubDispatch = "github_dispatch"
)

// BodyModes is every body mode.
var BodyModes = []string{BodyJSON, BodyEmpty, BodyGitHubDispatch}

// Limits. They bound one tenant's rows and one request's size; none is tunable.
const (
	MaxTargets     = 20
	maxNameLen     = 100
	maxURLLen      = 2048
	minSecretLen   = 16
	maxSecretLen   = 256
	maxHeaderName  = 64
	maxHeaderValue = 4096
	maxTypes       = 50
	// hintMinLen is the shortest value a hint shows the end of. Below it the
	// four characters would be too large a share of the value.
	hintMinLen = 16
)

// Sentinel errors; httpapi maps them to status codes.
var (
	ErrNotFound = errors.New("webhooks: target not found")
	// ErrInvalid carries the reason after it; the message is safe to show.
	ErrInvalid = errors.New("webhooks: invalid target")
	// ErrTooMany is a create past MaxTargets.
	ErrTooMany = errors.New("webhooks: the tenant has the maximum number of targets")
	// ErrNoKey is a secret or header value given to a server that has no key to
	// seal it with. Storing it readable instead is not an option.
	ErrNoKey = errors.New("webhooks: the server has no key to store secrets with")
	// ErrNotBuildHook is a build asked of a target that starts none.
	ErrNotBuildHook = errors.New("webhooks: only a build hook can be run")
	// ErrNotSigned is a new secret for a build hook, which has none.
	ErrNotSigned = errors.New("webhooks: a build hook is not signed")
	ErrDisabled  = errors.New("webhooks: the target is disabled")
	// ErrNothingFailed is a retry when the last call did not fail, or is being
	// tried again already.
	ErrNothingFailed = errors.New("webhooks: the last call did not fail")
	// ErrTooSoon is a second call by hand within ManualEvery.
	ErrTooSoon = errors.New("webhooks: the last call by hand was a moment ago")
)

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, args...))
}

// Target is one webhook target as a caller sees it.
type Target struct {
	ID           uuid.UUID `json:"id"`
	TenantID     uuid.UUID `json:"-"`
	Name         string    `json:"name"`
	URL          string    `json:"url"`
	Enabled      bool      `json:"enabled"`
	Events       []string  `json:"events"`
	ContentTypes []string  `json:"contentTypes"` // empty = every type
	BodyMode     string    `json:"bodyMode"`
	// HasSecret says a signing secret is stored. SecretHint is the end of it,
	// or "" for a short one.
	HasSecret  bool   `json:"hasSecret"`
	SecretHint string `json:"secretHint"`
	// HeaderName is the extra request header, "" for none. Its value is stored
	// like the secret; HeaderHint is the end of it.
	HeaderName string `json:"headerName"`
	HeaderHint string `json:"headerHint"`
	// LastCall is nil before the first call, and after the url was changed.
	LastCall *LastCall `json:"lastCall"`
	// FailedCall is the call that was given up and that nobody has dealt with:
	// a call that works, a retry, a run, a new address and turning the webhook
	// off all clear it.
	FailedCall *FailedCall `json:"-"`
	CreatedAt  time.Time   `json:"createdAt"`
	UpdatedAt  time.Time   `json:"updatedAt"`

	// Sealed values. Never serialized.
	SecretSealed []byte `json:"-"`
	HeaderSealed []byte `json:"-"`
}

// FailedCall is when a call was given up, and the status it got, 0 for no
// answer.
type FailedCall struct {
	At     time.Time `json:"at"`
	Status int       `json:"status"`
}

// Input is a create or a full update. The three pointer fields are write-only
// values: nil keeps what is stored, which on a create means none.
type Input struct {
	Name         string   `json:"name"`
	URL          string   `json:"url"`
	Enabled      *bool    `json:"enabled"` // nil = true on create, unchanged on update
	Events       []string `json:"events"`
	ContentTypes []string `json:"contentTypes"`
	BodyMode     string   `json:"bodyMode"` // "" = json
	// Secret: nil keeps, "" removes, anything else replaces.
	Secret *string `json:"secret"`
	// HeaderName "" means no extra header and removes a stored value.
	HeaderName string `json:"headerName"`
	// HeaderValue: nil keeps the stored value, which is only possible when the
	// header name and the host of the url are unchanged.
	HeaderValue *string `json:"headerValue"`
}

// Store persists targets. Every method is scoped to the tenant it is given.
type Store interface {
	List(ctx context.Context, tenant uuid.UUID) ([]Target, error)
	Get(ctx context.Context, tenant, id uuid.UUID) (Target, error)
	// Insert stores t (t.ID and t.TenantID set by the caller) unless the tenant
	// already has MaxTargets, which is ErrTooMany.
	Insert(ctx context.Context, t Target) (Target, error)
	// Replace overwrites every changeable column of the target with t's. The
	// last call is not among them: it goes when the url changes.
	Replace(ctx context.Context, t Target) (Target, error)
	Delete(ctx context.Context, tenant, id uuid.UUID) error
}

// Service is the targets resource: validation, sealing, then the store.
type Service struct {
	store  Store
	sealer *Sealer // nil = no key: a secret or header value is refused
	queue  Queue   // nil = no delivery log
	// Guard is the address rule a target's url is checked against when it is
	// written. The same rule is applied again, to the address actually
	// connected to, every time a request is sent.
	Guard Guard
	// KnownType reports whether a content type exists in the project. nil
	// accepts any name.
	KnownType func(ctx context.Context, project uuid.UUID, name string) bool
}

// NewService wires a store and an optional sealer.
func NewService(store Store, sealer *Sealer) *Service {
	return &Service{store: store, sealer: sealer}
}

// SetQueue gives the service the delivery log. Without one, Log is empty.
func (s *Service) SetQueue(q Queue) { s.queue = q }

// MaxLog is the most log rows one request returns.
const MaxLog = 200

// Log lists the target's deliveries, newest first. An unknown target, or
// another tenant's, is ErrNotFound rather than an empty log.
func (s *Service) Log(ctx context.Context, tenant, target uuid.UUID, limit int) ([]Delivery, error) {
	if _, err := s.store.Get(ctx, tenant, target); err != nil {
		return nil, err
	}
	if s.queue == nil {
		return []Delivery{}, nil
	}
	if limit <= 0 || limit > MaxLog {
		limit = MaxLog
	}
	return s.queue.Log(ctx, tenant, target, limit)
}

// ErrTestPending is a test asked for while the target's previous test is still
// waiting to be sent. One at a time: a test that cannot be delivered is retried
// for half an hour, and a button pressed again must not stack requests.
var ErrTestPending = errors.New("webhooks: a test event for this target is still waiting")

var errNoQueue = errors.New("webhooks: this server has no queue to send through")

// SendTest queues a test event for one target, enabled or not and whatever it
// subscribes to. It goes through the same queue, signing and address rules as
// a real event; the outcome is in the delivery log. editor is who asked.
func (s *Service) SendTest(ctx context.Context, tenant, target uuid.UUID, editor string) (Delivery, error) {
	if _, err := s.sendable(ctx, tenant, target); err != nil {
		return Delivery{}, err
	}
	recent, err := s.queue.Log(ctx, tenant, target, MaxLog)
	if err != nil {
		return Delivery{}, err
	}
	for _, d := range recent {
		if d.Event.Type == EventTest && d.State == StatePending {
			return Delivery{}, ErrTestPending
		}
	}
	ev := Event{ID: uuid.New(), TenantID: tenant, Type: EventTest, Editor: editor}
	if err := s.queue.EnqueueTest(ctx, ev, target); err != nil {
		return Delivery{}, err
	}
	return s.logged(ctx, tenant, target, func(d Delivery) bool { return d.Event.ID == ev.ID })
}

// Run starts a build by hand: a call that is sent at once, beside the ones that
// wait for their minute, and not tried again by itself. A second press within
// ManualEvery is the same build. The answer is the delivery's log row; editor
// is who asked.
func (s *Service) Run(ctx context.Context, tenant, target uuid.UUID, editor string) (Delivery, error) {
	t, err := s.sendable(ctx, tenant, target)
	if err == nil {
		err = t.runnable()
	}
	if err != nil {
		return Delivery{}, err
	}
	id, err := s.queue.EnqueueRun(ctx, Event{ID: uuid.New(), TenantID: tenant, Type: EventRun, Editor: editor}, target)
	if err != nil {
		return Delivery{}, err
	}
	return s.logged(ctx, tenant, target, func(d Delivery) bool { return d.ID == id })
}

// Retry sends the target's last call again when it failed: the same event under
// the same delivery id, so a receiver knows it. The answer is its log row.
func (s *Service) Retry(ctx context.Context, tenant, target uuid.UUID) (Delivery, error) {
	t, err := s.sendable(ctx, tenant, target)
	if err != nil {
		return Delivery{}, err
	}
	if !t.Enabled {
		return Delivery{}, ErrDisabled
	}
	id, err := s.queue.Requeue(ctx, tenant, target)
	if err != nil {
		return Delivery{}, err
	}
	return s.logged(ctx, tenant, target, func(d Delivery) bool { return d.ID == id })
}

// sendable is the target a person wants to send something to by hand.
func (s *Service) sendable(ctx context.Context, tenant, target uuid.UUID) (Target, error) {
	t, err := s.store.Get(ctx, tenant, target)
	if err == nil && s.queue == nil {
		err = errNoQueue
	}
	return t, err
}

// logged is the newest log row that is meant.
func (s *Service) logged(ctx context.Context, tenant, target uuid.UUID, meant func(Delivery) bool) (Delivery, error) {
	rows, err := s.queue.Log(ctx, tenant, target, MaxLog)
	if err != nil {
		return Delivery{}, err
	}
	if i := slices.IndexFunc(rows, meant); i >= 0 {
		return rows[i], nil
	}
	return Delivery{}, errors.New("webhooks: the call was queued but is not in the log")
}

// Build is what starts a build of the site: these events, of these content
// types (empty = every type).
type Build struct {
	Events       []string `json:"events"`
	ContentTypes []string `json:"contentTypes"`
}

// Builds lists what the tenant's enabled build hooks listen for, so a person
// who publishes can be told that the site follows. It says nothing else of the
// hooks: not everybody who publishes may see them.
func (s *Service) Builds(ctx context.Context, tenant uuid.UUID) ([]Build, error) {
	list, err := s.store.List(ctx, tenant)
	if err != nil {
		return nil, err
	}
	out := []Build{}
	for _, t := range list {
		if t.Enabled && t.BodyMode == BodyEmpty {
			out = append(out, Build{Events: t.Events, ContentTypes: t.ContentTypes})
		}
	}
	return out, nil
}

// Status is what somebody who may start a build, and not see where it is sent,
// is told of a webhook. Every field is named here, so that a new one of Target
// is not in it by accident.
type Status struct {
	ID       uuid.UUID   `json:"id"`
	Name     string      `json:"name"`
	CanRun   bool        `json:"canRun"`
	LastCall *CallStatus `json:"lastCall"`
}

// CallStatus is when a call was made and whether it worked.
type CallStatus struct {
	At        time.Time `json:"at"`
	Succeeded bool      `json:"succeeded"`
}

// Status is the target without what must stay with the Developers.
func (t *Target) Status() Status {
	out := Status{ID: t.ID, Name: t.Name, CanRun: t.runnable() == nil}
	if t.LastCall != nil {
		out.LastCall = &CallStatus{At: t.LastCall.At, Succeeded: t.LastCall.State == StateSucceeded}
	}
	return out
}

// runnable says why a person cannot send the target a call now, nil when they
// can.
func (t *Target) runnable() error {
	switch {
	case t.BodyMode != BodyEmpty:
		return ErrNotBuildHook
	case !t.Enabled:
		return ErrDisabled
	}
	return nil
}

// CanStoreSecrets reports whether the server has a key.
func (s *Service) CanStoreSecrets() bool { return s.sealer != nil }

// List returns the tenant's targets, oldest first.
func (s *Service) List(ctx context.Context, tenant uuid.UUID) ([]Target, error) {
	return s.store.List(ctx, tenant)
}

// FailedBuilds returns the build hooks whose last failure nobody has dealt
// with, the newest failure first.
func (s *Service) FailedBuilds(ctx context.Context, tenant uuid.UUID) ([]Target, error) {
	all, err := s.store.List(ctx, tenant)
	failed := slices.DeleteFunc(all, func(t Target) bool { return t.FailedCall == nil || t.runnable() != nil })
	slices.SortStableFunc(failed, func(a, b Target) int { return b.FailedCall.At.Compare(a.FailedCall.At) })
	return failed, err
}

// Get returns one target.
func (s *Service) Get(ctx context.Context, tenant, id uuid.UUID) (Target, error) {
	return s.store.Get(ctx, tenant, id)
}

// Delete removes a target.
func (s *Service) Delete(ctx context.Context, tenant, id uuid.UUID) error {
	return s.store.Delete(ctx, tenant, id)
}

// WithSecret is a target together with the secret that was made for it, which
// is shown this once and cannot be read again.
type WithSecret struct {
	Target
	Secret string `json:"secret,omitempty"`
}

// secretPrefix starts every secret made here, so one that turns up where it
// should not be can be recognized.
const secretPrefix = "rws_"

func newSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails
	return secretPrefix + base64.RawURLEncoding.EncodeToString(b)
}

// Create validates in and stores a new target. A target that gets JSON is
// always signed: without a secret in in, one is made and returned.
func (s *Service) Create(ctx context.Context, tenant uuid.UUID, in Input) (WithSecret, error) {
	made := ""
	if (in.BodyMode == "" || in.BodyMode == BodyJSON) && (in.Secret == nil || *in.Secret == "") {
		made = newSecret()
		in.Secret = &made
	}
	t := Target{ID: uuid.New(), TenantID: tenant, Enabled: true}
	if err := s.apply(ctx, tenant, &t, in); err != nil {
		return WithSecret{}, err
	}
	t, err := s.store.Insert(ctx, t)
	if err != nil {
		return WithSecret{}, err
	}
	return WithSecret{t, made}, nil
}

// RenewSecret makes a new signing secret. The old one signs nothing more.
func (s *Service) RenewSecret(ctx context.Context, tenant, id uuid.UUID) (WithSecret, error) {
	t, err := s.store.Get(ctx, tenant, id)
	if err != nil {
		return WithSecret{}, err
	}
	if t.BodyMode == BodyEmpty {
		return WithSecret{}, ErrNotSigned
	}
	made := newSecret()
	if err := s.applySecret(&t, &made); err != nil {
		return WithSecret{}, err
	}
	if t, err = s.store.Replace(ctx, t); err != nil {
		return WithSecret{}, err
	}
	return WithSecret{t, made}, nil
}

// Update validates in and replaces the target's fields. A secret or header
// value that in leaves out stays as stored.
func (s *Service) Update(ctx context.Context, tenant, id uuid.UUID, in Input) (Target, error) {
	t, err := s.store.Get(ctx, tenant, id)
	if err != nil {
		return Target{}, err
	}
	if err := s.apply(ctx, tenant, &t, in); err != nil {
		return Target{}, err
	}
	return s.store.Replace(ctx, t)
}

// apply validates in and writes it onto t, sealing the write-only values.
func (s *Service) apply(ctx context.Context, tenant uuid.UUID, t *Target, in Input) error {
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxNameLen {
		return invalid("name is required, at most %d characters", maxNameLen)
	}
	if err := validateURL(in.URL, s.Guard); err != nil {
		return err
	}
	events, err := normalizeEvents(in.Events)
	if err != nil {
		return err
	}
	types, err := s.normalizeTypes(ctx, tenant, in.ContentTypes)
	if err != nil {
		return err
	}
	mode := in.BodyMode
	if mode == "" {
		mode = BodyJSON
	}
	if !slices.Contains(BodyModes, mode) {
		return invalid("bodyMode must be one of %s", strings.Join(BodyModes, ", "))
	}
	if err := s.applySecret(t, in.Secret); err != nil {
		return err
	}
	if err := s.applyHeader(t, in.HeaderName, in.HeaderValue, origin(t.URL) == origin(in.URL)); err != nil {
		return err
	}
	t.Name, t.URL, t.Events, t.ContentTypes, t.BodyMode = name, in.URL, events, types, mode
	if in.Enabled != nil {
		t.Enabled = *in.Enabled
	}
	return nil
}

func (s *Service) applySecret(t *Target, secret *string) error {
	switch {
	case secret == nil:
		return nil
	case *secret == "":
		t.HasSecret, t.SecretHint, t.SecretSealed = false, "", nil
		return nil
	}
	if len(*secret) < minSecretLen || len(*secret) > maxSecretLen {
		return invalid("secret must be %d to %d characters", minSecretLen, maxSecretLen)
	}
	sealed, err := s.seal(t, fieldSecret, *secret)
	if err != nil {
		return err
	}
	t.HasSecret, t.SecretHint, t.SecretSealed = true, hint(*secret), sealed
	return nil
}

// origin is the server a URL is sent to: scheme, host and port.
func origin(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	port := u.Port()
	if port == "" {
		port = map[string]string{"https": "443", "http": "80"}[u.Scheme]
	}
	return u.Scheme + "://" + strings.ToLower(u.Hostname()) + ":" + port
}

func (s *Service) applyHeader(t *Target, name string, value *string, sameServer bool) error {
	if name == "" {
		if value != nil && *value != "" {
			return invalid("headerValue needs a headerName")
		}
		t.HeaderName, t.HeaderHint, t.HeaderSealed = "", "", nil
		return nil
	}
	if err := validateHeaderName(name); err != nil {
		return err
	}
	if value == nil {
		// Keeping a value under a new name would send a stored token in a
		// header its writer never chose.
		if !strings.EqualFold(name, t.HeaderName) || len(t.HeaderSealed) == 0 {
			return invalid("headerValue is required when the header is new or renamed")
		}
		// The value was given for one server and is not handed to another.
		if !sameServer {
			return invalid("headerValue is required again when the host of the url changes")
		}
		t.HeaderName = name
		return nil
	}
	if err := validateHeaderValue(*value); err != nil {
		return err
	}
	sealed, err := s.seal(t, fieldHeader, *value)
	if err != nil {
		return err
	}
	t.HeaderName, t.HeaderHint, t.HeaderSealed = name, hint(*value), sealed
	return nil
}

func (s *Service) seal(t *Target, field, value string) ([]byte, error) {
	if s.sealer == nil {
		return nil, ErrNoKey
	}
	return s.sealer.Seal(t.TenantID, t.ID, field, value), nil
}

// Secret opens the target's signing secret; "" when it has none.
func (s *Service) Secret(t Target) (string, error) { return s.open(t, fieldSecret, t.SecretSealed) }

// HeaderValue opens the target's extra header value; "" when it has none.
func (s *Service) HeaderValue(t Target) (string, error) {
	return s.open(t, fieldHeader, t.HeaderSealed)
}

func (s *Service) open(t Target, field string, sealed []byte) (string, error) {
	if len(sealed) == 0 {
		return "", nil
	}
	if s.sealer == nil {
		return "", ErrNoKey
	}
	return s.sealer.Open(t.TenantID, t.ID, field, sealed)
}

// hint is what a caller sees of a stored value: its last four characters, and
// nothing at all of a short one.
func hint(v string) string {
	if len(v) < hintMinLen {
		return ""
	}
	r := []rune(v)
	return "…" + string(r[len(r)-4:])
}

// ValidateURL checks a target URL against the production rule: absolute
// https, a host, no credentials, no fragment, and not an address that is
// private, loopback, link-local or otherwise not public.
func ValidateURL(raw string) error { return validateURL(raw, Guard{}) }

// validateURL is ValidateURL under a given guard. A host written as a NAME is
// not resolved here: what it resolves to is decided when a request is sent,
// because a name can resolve differently later.
func validateURL(raw string, guard Guard) error {
	if raw == "" || len(raw) > maxURLLen {
		return invalid("url is required, at most %d characters", maxURLLen)
	}
	if strings.TrimSpace(raw) != raw || strings.ContainsFunc(raw, unicode.IsControl) {
		return invalid("url must not contain spaces or control characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return invalid("url is not a valid URL")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !guard.AllowPrivate) {
		return invalid("url must be https")
	}
	if u.Hostname() == "" || u.Opaque != "" {
		return invalid("url must have a host")
	}
	if u.User != nil {
		return invalid("url must not carry credentials; use the extra header")
	}
	if u.Fragment != "" || strings.Contains(raw, "#") {
		return invalid("url must not have a fragment")
	}
	if err := guard.CheckURL(u); err != nil {
		return invalid("url points at an address a webhook may not be sent to (%s)",
			strings.TrimPrefix(err.Error(), ErrAddress.Error()+": "))
	}
	return nil
}

func normalizeEvents(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, invalid("events must name at least one of %s", strings.Join(Events, ", "))
	}
	out := make([]string, 0, len(Events))
	for _, e := range in {
		if !slices.Contains(Events, e) {
			return nil, invalid("unknown event %q; events are %s", e, strings.Join(Events, ", "))
		}
	}
	for _, e := range Events { // stored in one order, without duplicates
		if slices.Contains(in, e) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *Service) normalizeTypes(ctx context.Context, tenant uuid.UUID, in []string) ([]string, error) {
	if len(in) > maxTypes {
		return nil, invalid("contentTypes holds at most %d names", maxTypes)
	}
	out := make([]string, 0, len(in))
	for _, typ := range in {
		if typ == "" || (s.KnownType != nil && !s.KnownType(ctx, tenant, typ)) {
			return nil, invalid("unknown content type %q", typ)
		}
		if !slices.Contains(out, typ) {
			out = append(out, typ)
		}
	}
	slices.Sort(out)
	return out, nil
}

// reservedHeaders are set by the sender or by the transport. A target must not
// be able to replace them.
var reservedHeaders = []string{
	"host", "content-length", "content-type", "transfer-encoding", "connection",
	"upgrade", "te", "trailer", "expect", "proxy-authorization", "proxy-connection",
	"keep-alive", "user-agent", "idempotency-key",
}

// reservedHeaderPrefix is the sender's own namespace (signature, event id).
const reservedHeaderPrefix = "x-resotone-"

func validateHeaderName(name string) error {
	if len(name) > maxHeaderName {
		return invalid("headerName is at most %d characters", maxHeaderName)
	}
	for _, r := range name {
		ok := r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
		if !ok {
			return invalid("headerName may hold letters, digits, - and _ only")
		}
	}
	lower := strings.ToLower(name)
	if slices.Contains(reservedHeaders, lower) || strings.HasPrefix(lower, reservedHeaderPrefix) {
		return invalid("headerName %q is set by the sender and cannot be replaced", name)
	}
	return nil
}

func validateHeaderValue(v string) error {
	if v == "" || len(v) > maxHeaderValue {
		return invalid("headerValue is required, at most %d characters", maxHeaderValue)
	}
	for _, r := range v {
		// Visible ASCII and space only: no line break can start a second header.
		if r < 0x20 || r > 0x7e {
			return invalid("headerValue may hold printable ASCII only")
		}
	}
	if strings.TrimSpace(v) != v {
		return invalid("headerValue must not start or end with a space")
	}
	return nil
}

// Wants reports whether the target is enabled and asks for this event on this
// content type.
func (t Target) Wants(event, contentType string) bool {
	if !t.Enabled || !slices.Contains(t.Events, event) {
		return false
	}
	return len(t.ContentTypes) == 0 || slices.Contains(t.ContentTypes, contentType)
}
