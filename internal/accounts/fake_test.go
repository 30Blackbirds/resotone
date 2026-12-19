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
)

// memStore is a Store in memory, with the same rules as PostgresStore.
type memStore struct {
	mu       sync.Mutex
	accounts map[uuid.UUID]Account
	links    []*memLink
	sessions []*memSession
	fail     error // returned by every call when set
}

type memLink struct {
	Link
	used bool
}

type memSession struct {
	Session
	ended bool
}

func newMemStore() *memStore { return &memStore{accounts: map[uuid.UUID]Account{}} }

func (m *memStore) AccountByEmail(_ context.Context, email string) (Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return Account{}, m.fail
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
	if m.fail != nil {
		return Account{}, m.fail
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

func (m *memStore) IssueLink(_ context.Context, l Link, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	for _, o := range m.links {
		if o.Person == l.Person && o.Purpose == l.Purpose {
			o.used = true
		}
	}
	m.links = append(m.links, &memLink{Link: l})
	return nil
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

func (m *memStore) Confirm(_ context.Context, person uuid.UUID, now time.Time) error {
	return m.update(person, func(a *Account) error {
		if a.ConfirmedAt == nil {
			a.ConfirmedAt = &now
		}
		return nil
	})
}

func (m *memStore) SetPassword(_ context.Context, person uuid.UUID, hash string, _ time.Time) error {
	return m.update(person, func(a *Account) error { a.PasswordHash = hash; return nil })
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
	return m.update(person, func(a *Account) error {
		a.Email = email
		if a.ConfirmedAt == nil {
			a.ConfirmedAt = &now
		}
		return nil
	})
}

func (m *memStore) StartSession(_ context.Context, s Session, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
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

func (m *memStore) EndSessions(_ context.Context, person uuid.UUID, keep []byte, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail != nil {
		return m.fail
	}
	for _, s := range m.sessions {
		if s.Person == person && !bytes.Equal(s.Hash, keep) {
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
