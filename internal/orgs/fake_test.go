package orgs

import (
	"context"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
	"github.com/30blackbirds/resotone/internal/auth"
)

// Fake is Management in memory, for tests of the handlers that need no
// database (US-R056). It keeps organisations, their members, projects and
// project members; TestManagementContract holds it to what Store does. What it
// does not have (invitations, moves, duplicates, a project's counts and summary) panics,
// and is tested on Postgres only.
type Fake struct {
	Management // nil: the methods Fake does not have
	mu         sync.Mutex
	people     map[uuid.UUID]*MePerson
	orgs       map[uuid.UUID]*fakeOrg
	orgSlugs   map[string]uuid.UUID
}

type fakeOrg struct {
	Organisation
	members  map[uuid.UUID]*fakeMember
	projects []*fakeProject
	slugs    map[string]uuid.UUID
}

type fakeMember struct {
	role     OrgRole
	disabled bool
}

type fakeProject struct {
	Project
	members map[uuid.UUID]auth.Role
}

// NewFake returns an empty store.
func NewFake() *Fake {
	return &Fake{people: map[uuid.UUID]*MePerson{}, orgs: map[uuid.UUID]*fakeOrg{}, orgSlugs: map[string]uuid.UUID{}}
}

// Login implements auth.UserStore: a person is their sub.
func (f *Fake) Login(_ context.Context, id auth.Identity) (auth.UserRecord, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	pid := uuid.NewSHA1(uuid.NameSpaceURL, []byte(id.Issuer+"|"+id.Sub))
	if f.people[pid] == nil {
		f.people[pid] = &MePerson{ID: pid, DisplayName: id.DisplayName}
	}
	return auth.UserRecord{ID: pid}, nil
}

// org is requireOrg.
func (f *Fake) org(ctx context.Context, id, person uuid.UUID, min OrgRole, allowDeleted bool) (*fakeOrg, *fakeMember, error) {
	o := f.orgs[id]
	if o == nil || o.members[person] == nil || (o.DeletedAt != nil && !allowDeleted) {
		return nil, nil, ErrNotFound
	}
	m := o.members[person]
	if m.disabled {
		return nil, nil, forbidden("account disabled")
	}
	if err := secondStep(ctx, m.role); err != nil {
		return nil, nil, err
	}
	if !m.role.AtLeast(min) {
		return nil, nil, forbidden("requires organisation role %s", min)
	}
	return o, m, nil
}

// project is requireProject.
func (f *Fake) project(ctx context.Context, id, person uuid.UUID, allowDeleted bool) (*fakeOrg, *fakeProject, auth.Role, error) {
	for _, o := range f.orgs {
		for _, p := range o.projects {
			m := o.members[person]
			if p.ID != id || m == nil {
				continue
			}
			role, _ := Standing(p.members[person], m.role)
			if role == auth.RoleNone || ((p.DeletedAt != nil || o.DeletedAt != nil) && !allowDeleted) {
				return nil, nil, 0, ErrNotFound
			}
			if m.disabled {
				return nil, nil, 0, forbidden("account disabled")
			}
			if err := secondStep(ctx, role); err != nil {
				return nil, nil, 0, err
			}
			return o, p, role, nil
		}
	}
	return nil, nil, 0, ErrNotFound
}

func (o *fakeOrg) view(role OrgRole) Organisation {
	out := o.Organisation
	out.Role, out.MemberCount = role.String(), len(o.members)
	for _, p := range o.projects {
		if p.DeletedAt == nil {
			out.ProjectCount++
		}
	}
	return out
}

func (p *fakeProject) view(role auth.Role, via string) Project {
	out := p.Project
	out.Role, out.Via = role.String(), via
	return out
}

func claim(taken map[string]uuid.UUID, id uuid.UUID) func(string) (bool, error) {
	return func(slug string) (bool, error) {
		if owner, ok := taken[slug]; ok {
			return owner == id, nil
		}
		taken[slug] = id
		return true, nil
	}
}

// HasOpen implements Management: there are no invitations here.
func (f *Fake) HasOpen(context.Context, uuid.UUID) (bool, error) { return false, nil }

// AcceptOpen implements Management.
func (f *Fake) AcceptOpen(context.Context, uuid.UUID, string) ([]Acceptance, error) { return nil, nil }

// Me implements Management.
func (f *Fake) Me(_ context.Context, caller uuid.UUID, _ string) (Me, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return Me{Person: *f.people[caller], Orgs: []MeOrg{}, Invitations: []Invitation{}}, nil
}

// CreateOrganisation implements Management.
func (f *Fake) CreateOrganisation(ctx context.Context, caller uuid.UUID, name, slug string) (Organisation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, err := NormalizeName(name)
	if err != nil {
		return Organisation{}, err
	}
	derived := slug == ""
	if derived {
		slug = SlugFromName(name)
	} else if err := CheckOrgSlug(slug); err != nil {
		return Organisation{}, err
	}
	if err := secondStep(ctx, OrgOwner); err != nil {
		return Organisation{}, err
	}
	o := &fakeOrg{
		Organisation: Organisation{ID: uuid.New(), Name: name, Version: 1, CreatedAt: time.Now()},
		members:      map[uuid.UUID]*fakeMember{caller: {role: OrgOwner}}, slugs: map[string]uuid.UUID{},
	}
	if o.Slug, err = pickSlug(slug, derived, "", claim(f.orgSlugs, o.ID)); err != nil {
		return Organisation{}, err
	}
	f.orgs[o.ID] = o
	return o.view(OrgOwner), nil
}

// ListOrganisations implements Management.
func (f *Fake) ListOrganisations(ctx context.Context, caller uuid.UUID, deleted bool, page Page) ([]Organisation, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := []Organisation{}
	for _, o := range f.orgs {
		m := o.members[caller]
		if m != nil && !m.disabled && (o.DeletedAt != nil) == deleted && (!deleted || m.role == OrgOwner) {
			out = append(out, o.view(m.role))
		}
	}
	if deleted && len(out) > 0 {
		if err := secondStep(ctx, OrgOwner); err != nil {
			return nil, 0, err
		}
	}
	slices.SortFunc(out, func(a, b Organisation) int { return strings.Compare(a.Name, b.Name) })
	return pageOf(out, page), len(out), nil
}

// GetOrganisation implements Management.
func (f *Fake) GetOrganisation(ctx context.Context, caller, org uuid.UUID) (Organisation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, m, err := f.org(ctx, org, caller, OrgMember, false)
	if err != nil {
		return Organisation{}, err
	}
	return o.view(m.role), nil
}

// UpdateOrganisation implements Management.
func (f *Fake) UpdateOrganisation(ctx context.Context, caller, org uuid.UUID, p OrgPatch) (Organisation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, m, err := f.org(ctx, org, caller, OrgAdmin, false)
	if err != nil {
		return Organisation{}, err
	}
	if p.Version != nil && *p.Version != o.Version {
		return Organisation{}, ErrPrecondition
	}
	if p.Name != nil {
		if o.Name, err = NormalizeName(*p.Name); err != nil {
			return Organisation{}, err
		}
	}
	if p.Slug != nil && *p.Slug != o.Slug {
		if m.role < OrgOwner {
			return Organisation{}, forbidden("changing the slug requires organisation role owner")
		}
		if err := CheckOrgSlug(*p.Slug); err != nil {
			return Organisation{}, err
		}
		if _, err := pickSlug(*p.Slug, false, "", claim(f.orgSlugs, org)); err != nil {
			return Organisation{}, err
		}
		o.Slug = *p.Slug
	}
	o.Version++
	return o.view(m.role), nil
}

// DeleteOrganisation implements Management.
func (f *Fake) DeleteOrganisation(ctx context.Context, caller, org uuid.UUID, confirm string, version *int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, _, err := f.org(ctx, org, caller, OrgOwner, false)
	switch {
	case err != nil:
		return err
	case version != nil && *version != o.Version:
		return ErrPrecondition
	case confirm != o.Slug:
		return invalid("confirm must be the organisation's slug")
	case len(o.projects) > 0:
		return conflict("the organisation still has %d project(s); delete or move them first", len(o.projects))
	}
	now := time.Now()
	o.DeletedAt = &now
	o.Version++
	return nil
}

// RestoreOrganisation implements Management.
func (f *Fake) RestoreOrganisation(ctx context.Context, caller, org uuid.UUID) (Organisation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, m, err := f.org(ctx, org, caller, OrgOwner, true)
	if err != nil {
		return Organisation{}, err
	}
	if o.DeletedAt == nil {
		return Organisation{}, conflict("the organisation is not deleted")
	}
	o.DeletedAt = nil
	o.Version++
	return o.view(m.role), nil
}

func (f *Fake) member(o *fakeOrg, person uuid.UUID) Member {
	m := o.members[person]
	return Member{PersonID: person, DisplayName: f.people[person].DisplayName, Role: m.role.String(), Status: memberStatus(m.disabled), Projects: []MemberProject{}}
}

// ListMembers implements Management.
func (f *Fake) ListMembers(ctx context.Context, caller, org uuid.UUID) (MemberList, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, m, err := f.org(ctx, org, caller, OrgMember, false)
	if err != nil {
		return MemberList{}, err
	}
	out := MemberList{MemberCount: len(o.members)}
	if m.role >= OrgAdmin {
		for id := range o.members {
			out.Members = append(out.Members, f.member(o, id))
		}
	}
	return out, nil
}

// Activity implements Management. Fake writes no entries.
func (f *Fake) Activity(ctx context.Context, caller, org uuid.UUID, q activity.Query) (activity.Answer, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, _, err := f.org(ctx, org, caller, OrgAdmin, false)
	if err != nil {
		return activity.Answer{}, err
	}
	if q.Person != uuid.Nil && o.members[q.Person] == nil {
		return activity.Answer{}, activity.ErrUnknownMember
	}
	return activity.Page{}.Answer(nil, nil, q.Zone), nil
}

// AddMember implements Management.
func (f *Fake) AddMember(ctx context.Context, caller, org, person uuid.UUID, role string) (Member, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := ParseOrgRole(role)
	if !ok {
		return Member{}, false, invalid("role must be member, admin or owner")
	}
	o, m, err := f.org(ctx, org, caller, OrgAdmin, false)
	if err != nil {
		return Member{}, false, err
	}
	if !CanSetOrgRole(m.role, OrgNone, r) {
		return Member{}, false, forbidden("cannot give organisation role %s", r)
	}
	if cur := o.members[person]; cur != nil {
		if cur.disabled {
			return Member{}, false, coded("member_disabled", conflict("already a member, but disabled here; enable them instead"))
		}
		if cur.role != r {
			return Member{}, false, conflict("already a member; change the role instead")
		}
		return f.member(o, person), false, nil
	}
	known := func(o *fakeOrg) bool {
		me := o.members[caller]
		return o.DeletedAt == nil && me != nil && !me.disabled && me.role >= OrgAdmin && o.members[person] != nil
	}
	if !slices.ContainsFunc(slices.Collect(maps.Values(f.orgs)), known) {
		return Member{}, false, ErrNotFound
	}
	o.members[person] = &fakeMember{role: r}
	return f.member(o, person), true, nil
}

// lastOwner is guardLastOwner.
func (o *fakeOrg) lastOwner(person uuid.UUID) error {
	for id, m := range o.members {
		if id != person && m.role == OrgOwner && !m.disabled {
			return nil
		}
	}
	return errLastOwner
}

// SetMemberRole implements Management.
func (f *Fake) SetMemberRole(ctx context.Context, caller, org, person uuid.UUID, role string) (Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := ParseOrgRole(role)
	if !ok {
		return Member{}, invalid("role must be member, admin or owner")
	}
	o, m, err := f.org(ctx, org, caller, OrgAdmin, false)
	if err != nil {
		return Member{}, err
	}
	cur := o.members[person]
	if cur == nil {
		return Member{}, ErrNotFound
	}
	if cur.role != r {
		if !CanSetOrgRole(m.role, cur.role, r) {
			return Member{}, forbidden("cannot change organisation role %s to %s", cur.role, r)
		}
		if cur.role == OrgOwner {
			if err := o.lastOwner(person); err != nil {
				return Member{}, err
			}
		}
		cur.role = r
	}
	return f.member(o, person), nil
}

// SetMemberDisabled implements Management.
func (f *Fake) SetMemberDisabled(ctx context.Context, caller, org, person uuid.UUID, disabled bool) (Member, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, m, err := f.org(ctx, org, caller, OrgAdmin, false)
	if err != nil {
		return Member{}, err
	}
	cur := o.members[person]
	if cur == nil {
		return Member{}, ErrNotFound
	}
	if !CanRemoveOrgMember(m.role, cur.role) {
		return Member{}, forbidden("blocking an owner requires organisation role owner")
	}
	if disabled && !cur.disabled && cur.role == OrgOwner {
		if err := o.lastOwner(person); err != nil {
			return Member{}, err
		}
	}
	cur.disabled = disabled
	return f.member(o, person), nil
}

// RemoveMember implements Management. It erases nobody.
func (f *Fake) RemoveMember(ctx context.Context, caller, org, person uuid.UUID, _ bool) (Removal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	min := OrgAdmin
	if caller == person {
		min = OrgMember
	}
	o, m, err := f.org(ctx, org, caller, min, false)
	if err != nil {
		return Removal{}, err
	}
	cur := o.members[person]
	if cur == nil {
		return Removal{}, ErrNotFound
	}
	if caller != person && !CanRemoveOrgMember(m.role, cur.role) {
		return Removal{}, forbidden("removing an owner requires organisation role owner")
	}
	if cur.role == OrgOwner {
		if err := o.lastOwner(person); err != nil {
			return Removal{}, err
		}
	}
	out := Removal{MembershipRemoved: true, Remains: []string{}}
	for _, p := range o.projects {
		if p.members[person] != auth.RoleNone {
			out.ProjectsRemoved++
			delete(p.members, person)
		}
	}
	delete(o.members, person)
	return out, nil
}

// ListOrgProjects implements Management, without the summaries.
func (f *Fake) ListOrgProjects(ctx context.Context, caller, org uuid.UUID, l ProjectList) ([]Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, m, err := f.org(ctx, org, caller, OrgMember, false)
	if err != nil {
		return nil, err
	}
	if l.Deleted && m.role < OrgOwner {
		return nil, forbidden("listing deleted projects requires organisation role owner")
	}
	out := []Project{}
	for _, p := range o.projects {
		role, via := Standing(p.members[caller], m.role)
		if role != auth.RoleNone && (p.DeletedAt != nil) == l.Deleted {
			out = append(out, p.view(role, via))
		}
	}
	return out, nil
}

// GetProject implements Management, without the counts.
func (f *Fake) GetProject(ctx context.Context, caller, project uuid.UUID, _ bool) (Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, p, _, err := f.project(ctx, project, caller, false)
	if err != nil {
		return Project{}, err
	}
	return p.view(Standing(p.members[caller], o.members[caller].role)), nil
}

// CreateProject implements Management. It checks the site URL and the locales
// and keeps neither.
func (f *Fake) CreateProject(ctx context.Context, caller, org uuid.UUID, in NewProject) (Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	name, err := NormalizeName(in.Name)
	if err != nil {
		return Project{}, err
	}
	slug, derived, err := projectSlugInput(name, in.Slug)
	if err != nil {
		return Project{}, err
	}
	if _, err := in.siteSettings(); err != nil {
		return Project{}, err
	}
	if in.ComponentsFrom != nil {
		if _, _, _, err := f.project(ctx, *in.ComponentsFrom, caller, false); err != nil {
			return Project{}, errNoSource
		}
	}
	o, _, err := f.org(ctx, org, caller, OrgAdmin, true)
	if err != nil {
		return Project{}, err
	}
	if o.DeletedAt != nil {
		return Project{}, errOrgDeleted
	}
	p := &fakeProject{
		Project: Project{ID: uuid.New(), OrgID: org, Name: name, Version: 1, CreatedAt: time.Now()},
		members: map[uuid.UUID]auth.Role{caller: auth.RoleAdmin},
	}
	if p.Slug, err = pickSlug(slug, derived, "", claim(o.slugs, p.ID)); err != nil {
		return Project{}, err
	}
	o.projects = append(o.projects, p)
	return p.view(auth.RoleAdmin, ViaDirect), nil
}

// UpdateProject implements Management.
func (f *Fake) UpdateProject(ctx context.Context, caller, project uuid.UUID, in ProjectPatch) (Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, p, role, err := f.project(ctx, project, caller, false)
	if err != nil {
		return Project{}, err
	}
	if !role.AtLeast(auth.RoleAdmin) {
		return Project{}, forbidden("requires role admin")
	}
	if in.Version != nil && *in.Version != p.Version {
		return Project{}, ErrPrecondition
	}
	if in.Name != nil {
		if p.Name, err = NormalizeName(*in.Name); err != nil {
			return Project{}, err
		}
	}
	if in.Slug != nil && *in.Slug != p.Slug {
		if err := CheckProjectSlug(*in.Slug); err != nil {
			return Project{}, err
		}
		if p.Slug, err = pickSlug(*in.Slug, false, "", claim(o.slugs, project)); err != nil {
			return Project{}, err
		}
	}
	p.Version++
	return p.view(role, ""), nil
}

// DeleteProject implements Management.
func (f *Fake) DeleteProject(ctx context.Context, caller, project uuid.UUID, confirm string, version *int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, p, _, err := f.project(ctx, project, caller, false)
	switch {
	case err != nil:
		return err
	case o.members[caller].role < OrgOwner:
		return forbidden("deleting a project requires organisation role owner")
	case version != nil && *version != p.Version:
		return ErrPrecondition
	case confirm != p.Slug:
		return invalid("confirm must be the project's slug")
	}
	now := time.Now()
	p.DeletedAt = &now
	p.Version++
	return nil
}

// RestoreProject implements Management.
func (f *Fake) RestoreProject(ctx context.Context, caller, project uuid.UUID) (Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, p, role, err := f.project(ctx, project, caller, true)
	switch {
	case err != nil:
		return Project{}, err
	case o.members[caller].role < OrgOwner:
		return Project{}, forbidden("restoring a project requires organisation role owner")
	case p.DeletedAt == nil:
		return Project{}, conflict("the project is not deleted")
	}
	p.DeletedAt = nil
	p.Version++
	return p.view(role, ""), nil
}

// ListProjectMembers implements Management.
func (f *Fake) ListProjectMembers(ctx context.Context, caller, project uuid.UUID, everyone bool) ([]ProjectMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, p, role, err := f.project(ctx, project, caller, false)
	if err != nil {
		return nil, err
	}
	if !role.AtLeast(auth.RoleAdmin) {
		return nil, forbidden("requires role admin")
	}
	out := []ProjectMember{}
	for id := range o.members {
		if m := f.projectMember(o, p, id); everyone || m.Role != auth.RoleNone.String() {
			out = append(out, m)
		}
	}
	return out, nil
}

func (f *Fake) projectMember(o *fakeOrg, p *fakeProject, person uuid.UUID) ProjectMember {
	role, via := Standing(p.members[person], o.members[person].role)
	return ProjectMember{PersonID: person, DisplayName: f.people[person].DisplayName, Role: role.String(), Via: via, OrgRole: o.members[person].role.String(), Status: memberStatus(o.members[person].disabled)}
}

// SetProjectMember implements Management.
func (f *Fake) SetProjectMember(ctx context.Context, caller, project, person uuid.UUID, role string) (ProjectMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := ParseProjectRole(role)
	if !ok {
		return ProjectMember{}, invalid("role must be viewer, editor, publisher, developer or admin")
	}
	o, p, mine, err := f.project(ctx, project, caller, false)
	if err != nil {
		return ProjectMember{}, err
	}
	if !CanGrantProjectRole(mine, r) {
		return ProjectMember{}, forbidden("cannot give role %s", r)
	}
	if o.members[person] == nil {
		return ProjectMember{}, conflict("not an organisation member")
	}
	p.members[person] = r
	return f.projectMember(o, p, person), nil
}

// RemoveProjectMember implements Management.
func (f *Fake) RemoveProjectMember(ctx context.Context, caller, project, person uuid.UUID) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	o, p, role, err := f.project(ctx, project, caller, false)
	if err != nil {
		return err
	}
	if person != caller && !role.AtLeast(auth.RoleAdmin) {
		return forbidden("requires role admin")
	}
	if p.members[person] == auth.RoleNone {
		if m := o.members[person]; m != nil && m.role >= OrgAdmin {
			if person != caller {
				return conflict("access comes from the organisation role; change that instead")
			}
			return conflict("access comes from the organisation role")
		}
		return ErrNotFound
	}
	delete(p.members, person)
	return nil
}

// Join makes a person a member, as an accepted invitation would.
func (f *Fake) Join(org, person, role string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, _ := ParseOrgRole(role)
	f.orgs[uuid.MustParse(org)].members[uuid.MustParse(person)] = &fakeMember{role: r}
}
