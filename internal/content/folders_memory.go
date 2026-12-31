package content

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/30blackbirds/resotone/internal/activity"
)

// memFolder is a stored folder; its counts are made when it is read.
type memFolder struct {
	tenant uuid.UUID
	Folder
}

// oldAddress is a row of document_addresses; the newest is last.
type oldAddress struct {
	document uuid.UUID
	slug     string
}

// mfolders is how the tenant's folders are looked up; the caller holds s.mu.
func (s *MemoryStore) mfolders(tenantID uuid.UUID) folderFinder {
	return folderFinder{
		byID: func(id uuid.UUID) (string, error) {
			if f, ok := s.folders[id]; ok && f.tenant == tenantID {
				return f.Path, nil
			}
			return "", ErrFolderNotFound
		},
		byPath: func(path string) (uuid.UUID, error) {
			for id, f := range s.folders {
				if f.tenant == tenantID && f.Path == path {
					return id, nil
				}
			}
			return uuid.Nil, &NoFolderError{Path: path}
		},
	}
}

// mfolder is a folder as callers see it, with its counts.
func (s *MemoryStore) mfolder(id uuid.UUID) Folder {
	f := s.folders[id].Folder
	for _, d := range s.byID {
		if d.DeletedAt == nil && sameFolder(d.FolderID, &id) {
			f.Pages++
			if d.Status == StatusPublished {
				f.Published++
			}
		}
	}
	return f
}

func (s *MemoryStore) mpathFree(tenantID, id uuid.UUID, path string) error {
	if other, err := s.mfolders(tenantID).byPath(path); err == nil && other != id {
		return &FolderTakenError{Name: s.folders[other].Name}
	}
	return nil
}

// Folders implements Folders.
func (s *MemoryStore) Folders(_ context.Context, tenantID uuid.UUID) ([]Folder, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]Folder, 0)
	for id, f := range s.folders {
		if f.tenant == tenantID {
			out = append(out, s.mfolder(id))
		}
	}
	slices.SortFunc(out, func(a, b Folder) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	return out, nil
}

// CreateFolder implements Folders.
func (s *MemoryStore) CreateFolder(ctx context.Context, tenantID uuid.UUID, name string, parent *uuid.UUID) (Folder, error) {
	name, path, err := cleanFolderName(name)
	if err != nil {
		return Folder{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if parent != nil {
		above, err := s.mfolders(tenantID).byID(*parent)
		if err != nil {
			return Folder{}, err
		}
		if folderDepth(above) >= MaxFolderDepth {
			return Folder{}, ErrFolderDepth
		}
		path = joinSlug(above, path)
	}
	if err := s.mpathFree(tenantID, uuid.Nil, path); err != nil {
		return Folder{}, err
	}
	now := s.now().UTC()
	f := Folder{ID: s.newUUID(), ParentID: parent, Name: name, Path: path, CreatedAt: now, UpdatedAt: now}
	s.folders[f.ID] = memFolder{tenant: tenantID, Folder: f}
	s.log.Record(ctx, folderEntry(activity.FolderCreated, tenantID, f))
	return f, nil
}

// RenameFolder implements Folders.
func (s *MemoryStore) RenameFolder(ctx context.Context, tenantID, id uuid.UUID, name string) (Folder, error) {
	name, part, err := cleanFolderName(name)
	if err != nil {
		return Folder{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	defer s.mwatch(ctx)()
	old, err := s.mfolders(tenantID).byID(id)
	if err != nil {
		return Folder{}, err
	}
	above, _ := SplitSlug(old)
	path := joinSlug(above, part)
	if err := s.mpathFree(tenantID, id, path); err != nil {
		return Folder{}, err
	}
	paths := map[uuid.UUID]string{}
	for fid, f := range s.folders {
		if f.tenant == tenantID && (fid == id || strings.HasPrefix(f.Path, old+"/")) {
			paths[fid] = path + strings.TrimPrefix(f.Path, old)
		}
	}
	if path != old {
		if err := s.mfollowFolders(ctx, paths); err != nil {
			return Folder{}, err
		}
	}
	was := s.folders[id].Name
	for fid, p := range paths {
		f := s.folders[fid]
		if f.Path, f.UpdatedAt = p, s.now().UTC(); fid == id {
			f.Name = name
		}
		s.folders[fid] = f
	}
	out := s.mfolder(id)
	if out.Name != was {
		s.log.Record(ctx, folderEntry(activity.FolderRenamed, tenantID, out))
	}
	return out, nil
}

// mfollowFolders is followFolders: every address is checked before one changes.
func (s *MemoryStore) mfollowFolders(ctx context.Context, paths map[uuid.UUID]string) error {
	moved := map[uuid.UUID]string{}
	for id, d := range s.byID {
		if d.DeletedAt != nil || d.FolderID == nil {
			continue
		}
		if path, ok := paths[*d.FolderID]; ok {
			c := s.saved(ctx, d)
			_, last := SplitSlug(c.Slug)
			if moved[id] = joinSlug(path, last); len(moved[id]) > maxSlug {
				return &AddressTooLongError{Title: c.Title}
			}
		}
	}
	for id, slug := range moved {
		d := s.byID[id]
		for _, o := range s.byID {
			if o.ID == id || o.TenantID != d.TenantID || o.Dataset != d.Dataset || o.Type != d.Type || o.DeletedAt != nil {
				continue
			}
			_, along := moved[o.ID]
			c := s.saved(ctx, o)
			if (o.Slug == slug && (o.Status == StatusPublished || !along)) || (c.Slug == slug && !along) {
				return &SlugTakenError{By: slugHolder{ID: o.ID, Title: c.Title}}
			}
		}
	}
	now := s.now().UTC()
	for id, slug := range moved {
		d := s.byID[id]
		if d.Status != StatusPublished {
			d.Slug, d.UpdatedAt = slug, now
			s.byID[id] = d
			continue
		}
		dr, ok := s.drafts[id]
		if !ok {
			dr = draftRow{Title: d.Title, Body: append(json.RawMessage(nil), d.Body...), Editor: changeFrom(ctx).Editor}
		}
		dr.Slug, dr.UpdatedAt = slug, now
		if sameContent(d, dr.Title, dr.Slug, dr.Body) {
			delete(s.drafts, id)
		} else {
			s.drafts[id] = dr
		}
	}
	return nil
}

// DeleteFolder implements Folders.
func (s *MemoryStore) DeleteFolder(ctx context.Context, tenantID, id uuid.UUID) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.mfolders(tenantID).byID(id); err != nil {
		return err
	}
	held := &FolderNotEmptyError{Pages: s.mfolder(id).Pages}
	for _, f := range s.folders {
		if sameFolder(f.ParentID, &id) {
			held.Folders++
		}
	}
	if held.Pages > 0 || held.Folders > 0 {
		return held
	}
	for did, d := range s.byID {
		if sameFolder(d.FolderID, &id) {
			s.mmoveTo(did, nil)
		}
	}
	s.log.Record(ctx, folderEntry(activity.FolderDeleted, tenantID, s.folders[id].Folder))
	delete(s.folders, id)
	return nil
}

func (s *MemoryStore) mmoveTo(id uuid.UUID, folder *uuid.UUID) {
	d := s.byID[id]
	d.FolderID = folder
	s.byID[id] = d
}

// mkeepAddress is keepAddress.
func (s *MemoryStore) mkeepAddress(was string, d Document) {
	s.addresses = slices.DeleteFunc(s.addresses, func(a oldAddress) bool {
		o := s.byID[a.document]
		return (a.slug == d.Slug && o.TenantID == d.TenantID && o.Dataset == d.Dataset && o.Type == d.Type) ||
			(a.slug == was && a.document == d.ID)
	})
	if was != "" && was != d.Slug {
		s.addresses = append(s.addresses, oldAddress{document: d.ID, slug: was})
	}
}

// MovedTo implements Store.
func (s *MemoryStore) MovedTo(_ context.Context, tenantID uuid.UUID, typ, slug string) (string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, a := range slices.Backward(s.addresses) {
		if d := s.byID[a.document]; a.slug == slug && d.TenantID == tenantID && d.Type == typ && d.DeletedAt == nil && d.Status == StatusPublished {
			return d.Slug, nil
		}
	}
	return "", ErrNotFound
}
