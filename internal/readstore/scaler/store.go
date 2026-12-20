// Package scaler provides the in-memory read store for the scaler view.
package scaler

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"sync"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// viewKey identifies a scaler inside a portal bucket.
type viewKey struct{ Kind, Name string }

// Store is an in-memory scaler projection indexed by portal, kind and name.
// It stores and returns copies, so callers never share slices with it. It is
// safe for concurrent use.
type Store struct {
	mu      sync.RWMutex
	portals map[string]map[viewKey]domainscaler.View
	syncs   map[string]domainscaler.SyncState
	// closed holds the portals purged by DeletePortal. Upsert and Move skip
	// them until ReplacePortal refills them, so a write decided from a stale
	// Portal read cannot bring a purged bucket back.
	closed map[string]bool
	// remote holds the portals whose bucket mirrors a remote portal
	// (written by ReplaceRemote). Upsert, Move and DeleteKindName leave
	// them alone, so a local write decided from a stale Portal read cannot
	// mix into the mirror.
	remote map[string]bool

	// seq numbers the incremental writes (Upsert, Move, DeleteKindName).
	seq uint64
	// refilling counts, per portal, the refills begun and not yet ended.
	refilling map[string]int
	// touched records, per portal with a refill in flight, the last
	// incremental write of each kind/name, so ReplacePortalSince can
	// replay the writes made after the refill listed its objects.
	touched map[string]map[viewKey]touch
}

// touch is an incremental write recorded during a refill. A nil view is a
// delete.
type touch struct {
	seq  uint64
	view *domainscaler.View
}

var (
	_ domainscaler.Reader = (*Store)(nil)
	_ domainscaler.Writer = (*Store)(nil)
)

// NewStore creates an empty Store.
func NewStore() *Store {
	return &Store{
		portals:   make(map[string]map[viewKey]domainscaler.View),
		syncs:     make(map[string]domainscaler.SyncState),
		closed:    make(map[string]bool),
		remote:    make(map[string]bool),
		refilling: make(map[string]int),
		touched:   make(map[string]map[viewKey]touch),
	}
}

func validate(view domainscaler.View) error {
	if view.Portal == "" || view.Kind == "" || view.Name == "" {
		return errors.New("scaler view needs a portal, a kind and a name")
	}
	return nil
}

// Upsert implements domainscaler.Writer.
func (s *Store) Upsert(_ context.Context, view domainscaler.View) error {
	if err := validate(view); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.upsertLocked(view)
	return nil
}

// Move implements domainscaler.Writer.
func (s *Store) Move(_ context.Context, view domainscaler.View, clearFrom []string) error {
	if err := validate(view); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, portal := range clearFrom {
		if portal != view.Portal {
			s.deleteLocked(portal, view.Kind, view.Name)
		}
	}
	s.upsertLocked(view)
	return nil
}

func (s *Store) upsertLocked(view domainscaler.View) {
	if s.remote[view.Portal] {
		return
	}
	stored := view.Clone()
	s.touchLocked(view.Portal, viewKey{Kind: view.Kind, Name: view.Name}, &stored)
	if s.closed[view.Portal] {
		return
	}
	s.setLocked(view.Portal, viewKey{Kind: view.Kind, Name: view.Name}, stored.Clone())
}

// DeleteKindName implements domainscaler.Writer.
func (s *Store) DeleteKindName(_ context.Context, kind, name string, portals []string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, portal := range portals {
		s.deleteLocked(portal, kind, name)
	}
	return nil
}

func (s *Store) deleteLocked(portal, kind, name string) {
	if s.remote[portal] {
		return
	}
	key := viewKey{Kind: kind, Name: name}
	s.touchLocked(portal, key, nil)
	s.deleteKeyLocked(portal, key)
}

// touchLocked records an incremental write of key in portal while a refill
// of portal is in flight. view is nil for a delete.
func (s *Store) touchLocked(portal string, key viewKey, view *domainscaler.View) {
	s.seq++
	if s.refilling[portal] == 0 {
		return
	}
	t, ok := s.touched[portal]
	if !ok {
		t = make(map[viewKey]touch)
		s.touched[portal] = t
	}
	t[key] = touch{seq: s.seq, view: view}
}

// BeginRefill implements domainscaler.Writer.
func (s *Store) BeginRefill(_ context.Context, portal string) (uint64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refilling[portal]++
	return s.seq, nil
}

// EndRefill implements domainscaler.Writer.
func (s *Store) EndRefill(_ context.Context, portal string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.endRefillLocked(portal)
	return nil
}

func (s *Store) endRefillLocked(portal string) {
	if s.refilling[portal] <= 1 {
		delete(s.refilling, portal)
		delete(s.touched, portal)
		return
	}
	s.refilling[portal]--
}

// ReplacePortal implements domainscaler.Writer.
func (s *Store) ReplacePortal(_ context.Context, portal string, views []domainscaler.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replaceLocked(portal, views, false)
	return nil
}

// ReplacePortalSince implements domainscaler.Writer.
func (s *Store) ReplacePortalSince(_ context.Context, portal string, views []domainscaler.View, mark uint64) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replaceLocked(portal, views, false)
	for key, t := range s.touched[portal] {
		if t.seq <= mark {
			continue
		}
		if t.view == nil {
			s.deleteKeyLocked(portal, key)
			continue
		}
		v := t.view.Clone()
		v.Portal = portal
		s.setLocked(portal, key, v)
	}
	if s.refilling[portal] > 0 {
		s.endRefillLocked(portal)
	}
	return nil
}

// ReplaceRemote implements domainscaler.Writer.
func (s *Store) ReplaceRemote(_ context.Context, portal string, views []domainscaler.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.replaceLocked(portal, views, true)
	return nil
}

func (s *Store) replaceLocked(portal string, views []domainscaler.View, remote bool) {
	delete(s.closed, portal)
	if remote {
		s.remote[portal] = true
	} else {
		delete(s.remote, portal)
	}
	delete(s.portals, portal)
	for _, v := range views {
		v = v.Clone()
		v.Portal = portal
		s.setLocked(portal, viewKey{Kind: v.Kind, Name: v.Name}, v)
	}
}

func (s *Store) setLocked(portal string, key viewKey, v domainscaler.View) {
	bucket, ok := s.portals[portal]
	if !ok {
		bucket = make(map[viewKey]domainscaler.View)
		s.portals[portal] = bucket
	}
	bucket[key] = v
}

func (s *Store) deleteKeyLocked(portal string, key viewKey) {
	bucket, ok := s.portals[portal]
	if !ok {
		return
	}
	delete(bucket, key)
	if len(bucket) == 0 {
		delete(s.portals, portal)
	}
}

// DeletePortal implements domainscaler.Writer.
func (s *Store) DeletePortal(_ context.Context, portal string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.portals, portal)
	delete(s.syncs, portal)
	delete(s.remote, portal)
	s.closed[portal] = true
	return nil
}

// RecordSync implements domainscaler.Writer.
func (s *Store) RecordSync(_ context.Context, portal string, state domainscaler.SyncState) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.syncs[portal] = state
	return nil
}

// SyncState implements domainscaler.Reader. A portal never synced has a
// zero SyncState.
func (s *Store) SyncState(_ context.Context, portal string) (domainscaler.SyncState, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.syncs[portal], nil
}

// List implements domainscaler.Reader. Views are sorted by kind then name.
func (s *Store) List(_ context.Context, portal string) ([]domainscaler.View, error) {
	s.mu.RLock()
	bucket := s.portals[portal]
	out := make([]domainscaler.View, 0, len(bucket))
	for _, v := range bucket {
		out = append(out, v.Clone())
	}
	s.mu.RUnlock()

	slices.SortFunc(out, func(a, b domainscaler.View) int {
		if c := cmp.Compare(a.Kind, b.Kind); c != 0 {
			return c
		}
		return cmp.Compare(a.Name, b.Name)
	})
	return out, nil
}
