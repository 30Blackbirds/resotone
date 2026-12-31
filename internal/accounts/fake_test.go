package accounts

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/mail"
	"github.com/30blackbirds/resotone/internal/orgs"
	"github.com/30blackbirds/resotone/internal/ratelimit"
)

// memStore is a Store in memory, with the same rules as PostgresStore.
type memStore struct {
	mu       sync.Mutex
	accounts map[uuid.UUID]Account
	links    []*memLink
	sessions []*memSession
	steps    memSteps
	fail     error // returned by every call when set
	// failOn is returned by the calls it names, for a failure part way
	// through a request.
	failOn map[string]error
}

// err is the failure a call named op returns, or nil; m.mu held.
func (m *memStore) err(op string) error {
	if m.fail != nil {
		return m.fail
	}
	return m.failOn[op]
}

type memLink struct {
	Link
	used bool
}

type memSession struct {
	Session
	ended bool
}

func newMemStore() *memStore {
	return &memStore{accounts: map[uuid.UUID]Account{}, steps: newMemSteps()}
}

func (m *memStore) AccountByEmail(_ context.Context, email string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("AccountByEmail"); err != nil {
		return Account{}, err
	}
	for _, a := range m.accounts {
		if a.Email == email {
			return a, nil
		}
	}
	return Account{}, errNoAccount
}

func (m *memStore) AccountByID(_ context.Context, id uuid.UUID) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("AccountByID"); err != nil {
		return Account{}, err
	}
	a, ok := m.accounts[id]
	if !ok {
		return a, errNoAccount
	}
	return a, nil
}

func (m *memStore) CreateAccount(_ context.Context, a Account, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	for _, b := range m.accounts {
		if b.Email == a.Email {
			return errEmailTaken
		}
	}
	m.accounts[a.ID] = a
	return nil
}

func (m *memStore) PendingEmail(_ context.Context, person uuid.UUID, now time.Time) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("PendingEmail"); err != nil {
		return "", err
	}
	for _, l := range slices.Backward(m.links) {
		if l.Person == person && l.Purpose == PurposeEmailChange && !l.used && now.Before(l.Expires) {
			return l.Email, nil
		}
	}
	return "", nil
}

func (m *memStore) IssueLink(_ context.Context, l Link, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("IssueLink"); err != nil {
		return err
	}
	for _, o := range m.links {
		if o.Person == l.Person && o.Purpose == l.Purpose {
			o.used = true
		}
	}
	m.links = append(m.links, &memLink{Link: l})
	return nil
}

func (m *memStore) LinkEmail(_ context.Context, hash []byte, purpose Purpose) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return "", m.fail
	}
	for _, l := range m.links {
		if bytes.Equal(l.Hash, hash) && l.Purpose == purpose {
			return l.Email, nil
		}
	}
	return "", errNoLink
}

func (m *memStore) UseLink(_ context.Context, hash []byte, purposes []Purpose, now time.Time) (Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return Link{}, m.fail
	}
	for _, l := range m.links {
		if bytes.Equal(l.Hash, hash) && slices.Contains(purposes, l.Purpose) {
			if l.used || !now.Before(l.Expires) {
				return l.Link, errLinkUsed
			}
			l.used = true
			return l.Link, nil
		}
	}
	return Link{}, errNoLink
}

func (m *memStore) update(person uuid.UUID, fn func(*Account) error) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	if err := m.failOn["update"]; err != nil {
		return err
	}
	a, ok := m.accounts[person]
	if !ok {
		return errNoAccount
	}
	if err := fn(&a); err != nil {
		return err
	}
	m.accounts[person] = a
	return nil
}

func (m *memStore) SetPassword(_ context.Context, c PasswordChange, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("SetPassword"); err != nil {
		return err
	}
	return m.setPassword(c)
}

// setPassword is SetPassword with m.mu held.
func (m *memStore) setPassword(c PasswordChange) error {
	a, ok := m.accounts[c.Person]
	if !ok {
		return errNoAccount
	}
	a.PasswordHash = c.Hash
	m.accounts[c.Person] = a
	m.endLinks(c.Person, c.KeepLink)
	if c.EndSessions {
		m.endSessions(c.Person, c.Keep)
	}
	return nil
}

// endSessions ends every session of person but keep; m.mu held.
func (m *memStore) endSessions(person uuid.UUID, keep []byte) {
	for _, s := range m.sessions {
		if s.Person == person && !bytes.Equal(s.Hash, keep) {
			s.ended = true
		}
	}
}

// endLinks ends every unused link but keep and half-finished sign-in of person; m.mu held.
func (m *memStore) endLinks(person uuid.UUID, keep []byte) {
	for _, l := range m.links {
		if l.Person == person && !bytes.Equal(l.Hash, keep) {
			l.used = true
		}
	}
	m.endChallenges(person)
}

func (m *memStore) SetPasswordByLink(_ context.Context, hash []byte, purpose Purpose, password func() string, now time.Time) (Link, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("SetPasswordByLink"); err != nil {
		return Link{}, err
	}
	for _, l := range m.links {
		if !bytes.Equal(l.Hash, hash) || l.Purpose != purpose {
			continue
		}
		a, ok := m.accounts[l.Person]
		if l.used || !now.Before(l.Expires) || !ok || a.Erased || a.Email != l.Email {
			return l.Link, errLinkUsed
		}
		l.used = true
		if err := m.setPassword(PasswordChange{Person: l.Person, Hash: password(), EndSessions: true}); err != nil {
			return l.Link, err
		}
		a = m.accounts[l.Person]
		if purpose == PurposeReset {
			a.RecoveredAt = &now
		} else if a.ConfirmedAt == nil {
			a.ConfirmedAt = &now
		}
		m.accounts[l.Person] = a
		return l.Link, nil
	}
	return Link{}, errNoLink
}

func (m *memStore) SetName(_ context.Context, person uuid.UUID, name string, _ time.Time) error {
	return m.update(person, func(a *Account) error { a.Name = name; return nil })
}

func (m *memStore) SetEmail(_ context.Context, person uuid.UUID, email string, now time.Time) error {
	m.mu.Lock()
	for id, b := range m.accounts {
		if id != person && b.Email == email {
			m.mu.Unlock()
			return errEmailTaken
		}
	}
	m.mu.Unlock()
	if err := m.update(person, func(a *Account) error {
		a.Email, a.RecoveredAt = email, &now
		if a.ConfirmedAt == nil {
			a.ConfirmedAt = &now
		}
		return nil
	}); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.endLinks(person, nil)
	return nil
}

func (m *memStore) StartSession(_ context.Context, s Session, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	if _, has := m.steps.apps[s.Person]; has {
		return errHasApp
	}
	m.sessions = append(m.sessions, &memSession{Session: s})
	return nil
}

func (m *memStore) SessionAccount(_ context.Context, hash []byte, now time.Time) (Session, Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return Session{}, Account{}, m.fail
	}
	for _, s := range m.sessions {
		if bytes.Equal(s.Hash, hash) && !s.ended && now.Before(s.Expires) {
			a, ok := m.accounts[s.Person]
			if !ok {
				return Session{}, Account{}, errNoSession
			}
			return s.Session, a, nil
		}
	}
	return Session{}, Account{}, errNoSession
}

func (m *memStore) EndSession(_ context.Context, hash []byte, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	for _, s := range m.sessions {
		if bytes.Equal(s.Hash, hash) {
			s.ended = true
		}
	}
	return nil
}

func (m *memStore) live(person uuid.UUID) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	for _, s := range m.sessions {
		if s.Person == person && !s.ended {
			n++
		}
	}
	return n
}

// outbox records what was queued.
type outbox struct {
	mu   sync.Mutex
	sent []mail.Message
	fail error
	// givenUp are the mails that could not be delivered, by what they are about.
	givenUp map[uuid.UUID]bool
}

func (o *outbox) Undelivered(_ context.Context, about ...uuid.UUID) (map[uuid.UUID]bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := map[uuid.UUID]bool{}
	for _, id := range about {
		out[id] = o.givenUp[id]
	}
	return out, o.fail
}

func (o *outbox) Enqueue(_ context.Context, m mail.Message) error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.fail != nil {
		return o.fail
	}
	if err := m.Valid(); err != nil {
		return err
	}
	o.sent = append(o.sent, m)
	return nil
}

func (o *outbox) last() mail.Message {
	o.mu.Lock()
	defer o.mu.Unlock()
	if len(o.sent) == 0 {
		return mail.Message{}
	}
	return o.sent[len(o.sent)-1]
}

func (o *outbox) count() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.sent)
}

// tokenIn is the token of the link in a mail body.
func tokenIn(body string) string {
	i := bytes.IndexByte([]byte(body), '#')
	if i < 0 {
		return ""
	}
	rest := body[i+1:]
	if j := bytes.IndexAny([]byte(rest), "\n "); j >= 0 {
		rest = rest[:j]
	}
	return rest
}

// clock is a Clock a test moves.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

// invitations is a fake of the organisations' invitation links.
type invitations struct {
	inv      orgs.Invitation
	hash     []byte
	err      error
	acceptBy uuid.UUID
}

func (f *invitations) LinkInvitation(_ context.Context, hash []byte) (orgs.Invitation, error) {
	if f.err != nil {
		return orgs.Invitation{}, f.err
	}
	if !bytes.Equal(hash, f.hash) {
		return orgs.Invitation{}, orgs.ErrNotFound
	}
	return f.inv, nil
}

func (f *invitations) AcceptLink(_ context.Context, person uuid.UUID, email string, hash []byte) (orgs.Acceptance, error) {
	if !bytes.Equal(hash, f.hash) || email != f.inv.Email {
		return orgs.Acceptance{}, errors.New("wrong invitation")
	}
	f.acceptBy = person
	return orgs.Acceptance{OrgID: f.inv.OrgID, OrgRole: f.inv.OrgRole}, nil
}

// givelessLimiter is a ratelimit.Memory whose Give fails.
type givelessLimiter struct{ *ratelimit.Memory }

func (givelessLimiter) Give(context.Context, []byte, ratelimit.Rule, time.Time) error {
	return errors.New("limiter down")
}
