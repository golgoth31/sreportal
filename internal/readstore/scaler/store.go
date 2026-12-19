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
}

var (
	_ domainscaler.Reader = (*Store)(nil)
	_ domainscaler.Writer = (*Store)(nil)
)

// NewStore creates an empty Store.
func NewStore() *Store {
	return &Store{
		portals: make(map[string]map[viewKey]domainscaler.View),
		syncs:   make(map[string]domainscaler.SyncState),
		closed:  make(map[string]bool),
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
	if s.closed[view.Portal] {
		return
	}
	bucket, ok := s.portals[view.Portal]
	if !ok {
		bucket = make(map[viewKey]domainscaler.View)
		s.portals[view.Portal] = bucket
	}
	bucket[viewKey{Kind: view.Kind, Name: view.Name}] = view.Clone()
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
	bucket, ok := s.portals[portal]
	if !ok {
		return
	}
	delete(bucket, viewKey{Kind: kind, Name: name})
	if len(bucket) == 0 {
		delete(s.portals, portal)
	}
}

// ReplacePortal implements domainscaler.Writer.
func (s *Store) ReplacePortal(_ context.Context, portal string, views []domainscaler.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.closed, portal)
	if len(views) == 0 {
		delete(s.portals, portal)
		return nil
	}
	bucket := make(map[viewKey]domainscaler.View, len(views))
	for _, v := range views {
		v = v.Clone()
		v.Portal = portal
		bucket[viewKey{Kind: v.Kind, Name: v.Name}] = v
	}
	s.portals[portal] = bucket
	return nil
}

// DeletePortal implements domainscaler.Writer.
func (s *Store) DeletePortal(_ context.Context, portal string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.portals, portal)
	delete(s.syncs, portal)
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
