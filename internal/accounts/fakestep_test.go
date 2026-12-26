package accounts

import (
	"bytes"
	"context"
	"slices"
	"time"

	"github.com/google/uuid"
)

// memSteps is the second sign-in step of a memStore, with the same rules as
// PostgresStore.
type memSteps struct {
	apps       map[uuid.UUID]App
	lastStep   map[uuid.UUID]int64 // the newest code that was used
	setups     map[uuid.UUID]AppSetup
	codes      map[uuid.UUID][][]byte // the unused recovery codes
	challenges []Challenge
}

func newMemSteps() memSteps {
	return memSteps{apps: map[uuid.UUID]App{}, lastStep: map[uuid.UUID]int64{}, setups: map[uuid.UUID]AppSetup{}, codes: map[uuid.UUID][][]byte{}}
}

func (m *memStore) hasApp(person uuid.UUID, has bool) {
	a := m.accounts[person]
	a.HasApp = has
	m.accounts[person] = a
}

// spend uses p up, or says that it was; m.mu held.
func (m *memStore) spend(p *Proof) error {
	if p == nil {
		return nil
	}
	if p.Recovery != nil {
		i := slices.IndexFunc(m.steps.codes[p.Person], func(h []byte) bool { return bytes.Equal(h, p.Recovery) })
		if i < 0 {
			return errCodeSpent
		}
		m.steps.codes[p.Person] = slices.Delete(m.steps.codes[p.Person], i, i+1)
	} else {
		app, ok := m.steps.apps[p.Person]
		if !ok || !bytes.Equal(app.Secret, p.Secret) || p.Step <= m.steps.lastStep[p.Person] {
			return errCodeSpent
		}
		m.steps.lastStep[p.Person] = p.Step
	}
	a := m.accounts[p.Person]
	a.RecoveredAt = nil
	m.accounts[p.Person] = a
	return nil
}

func (m *memStore) endChallenges(person uuid.UUID) {
	m.steps.challenges = slices.DeleteFunc(m.steps.challenges, func(c Challenge) bool { return c.Person == person })
}

func (m *memStore) App(_ context.Context, person uuid.UUID) (App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("App"); err != nil {
		return App{}, err
	}
	app, ok := m.steps.apps[person]
	if !ok {
		return app, errNoApp
	}
	app.CodesLeft = len(m.steps.codes[person])
	return app, nil
}

func (m *memStore) OldestApp(context.Context) (uuid.UUID, App, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("OldestApp"); err != nil {
		return uuid.Nil, App{}, err
	}
	var (
		who   uuid.UUID
		found App
		err   = errNoApp
	)
	for person, app := range m.steps.apps {
		if err != nil || app.Since.Before(found.Since) {
			who, found, err = person, app, nil
		}
	}
	return who, found, err
}

func (m *memStore) StartAppSetup(_ context.Context, s AppSetup, p *Proof, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("StartAppSetup"); err != nil {
		return err
	}
	if _, has := m.steps.apps[s.Person]; has && p == nil {
		return errHasApp
	}
	if err := m.spend(p); err != nil {
		return err
	}
	m.steps.setups[s.Person] = s
	return nil
}

func (m *memStore) AppSetup(_ context.Context, person uuid.UUID, session []byte, now time.Time) (AppSetup, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("AppSetup"); err != nil {
		return AppSetup{}, err
	}
	s, ok := m.steps.setups[person]
	if !ok || !bytes.Equal(s.Session, session) || !now.Before(s.Expires) {
		return AppSetup{}, errNoSetup
	}
	return s, nil
}

func (m *memStore) FinishAppSetup(_ context.Context, s AppSetup, step int64, codes [][]byte, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("FinishAppSetup"); err != nil {
		return err
	}
	if !bytes.Equal(m.steps.setups[s.Person].Secret, s.Secret) {
		return errNoSetup
	}
	delete(m.steps.setups, s.Person)
	m.steps.apps[s.Person] = App{Secret: s.Secret, Since: now}
	m.steps.lastStep[s.Person] = step
	m.steps.codes[s.Person] = codes
	m.hasApp(s.Person, true)
	m.endSessions(s.Person, s.Session)
	m.endChallenges(s.Person)
	return m.markStep(s.Session, now)
}

func (m *memStore) markStep(session []byte, now time.Time) error {
	for _, s := range m.sessions {
		if bytes.Equal(s.Hash, session) && !s.ended && now.Before(s.Expires) {
			s.StepAt = &now
			return nil
		}
	}
	return errNoSession
}

func (m *memStore) RemoveApp(_ context.Context, person uuid.UUID, p *Proof, keep []byte, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("RemoveApp"); err != nil {
		return err
	}
	if _, has := m.steps.apps[person]; !has {
		return errNoApp
	}
	if err := m.spend(p); err != nil {
		return err
	}
	delete(m.steps.apps, person)
	delete(m.steps.setups, person)
	delete(m.steps.codes, person)
	m.hasApp(person, false)
	m.endSessions(person, keep)
	m.endChallenges(person)
	return nil
}

func (m *memStore) SetRecoveryCodes(_ context.Context, p Proof, codes [][]byte, _ time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("SetRecoveryCodes"); err != nil {
		return err
	}
	if err := m.spend(&p); err != nil {
		return err
	}
	m.steps.codes[p.Person] = codes
	return nil
}

func (m *memStore) ConfirmStep(_ context.Context, session []byte, p Proof, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("ConfirmStep"); err != nil {
		return err
	}
	if err := m.spend(&p); err != nil {
		return err
	}
	return m.markStep(session, now)
}

func (m *memStore) StartChallenge(_ context.Context, c Challenge, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("StartChallenge"); err != nil {
		return err
	}
	m.steps.challenges = slices.DeleteFunc(m.steps.challenges, func(o Challenge) bool { return o.Person == c.Person && !now.Before(o.Expires) })
	m.steps.challenges = append(m.steps.challenges, c)
	return nil
}

func (m *memStore) challenge(hash []byte, now time.Time) int {
	return slices.IndexFunc(m.steps.challenges, func(c Challenge) bool { return bytes.Equal(c.Hash, hash) && now.Before(c.Expires) })
}

func (m *memStore) ChallengeAccount(_ context.Context, hash []byte, now time.Time) (Challenge, Account, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("ChallengeAccount"); err != nil {
		return Challenge{}, Account{}, err
	}
	i := m.challenge(hash, now)
	if i < 0 {
		return Challenge{}, Account{}, errNoChallenge
	}
	c := m.steps.challenges[i]
	return c, m.accounts[c.Person], nil
}

func (m *memStore) FinishChallenge(_ context.Context, hash []byte, p Proof, ss Session, now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.err("FinishChallenge"); err != nil {
		return err
	}
	i := m.challenge(hash, now)
	if i < 0 {
		return errNoChallenge
	}
	if err := m.spend(&p); err != nil {
		return err
	}
	m.steps.challenges = slices.Delete(m.steps.challenges, i, i+1)
	m.sessions = append(m.sessions, &memSession{Session: ss})
	return nil
}
