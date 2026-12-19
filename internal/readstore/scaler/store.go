// Package scaler provides the in-memory read store for the scaler view.
package scaler

import (
	"cmp"
	"context"
	"slices"
	"sync"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

// viewKey identifies a scaler inside a portal.
type viewKey struct{ Kind, Name string }

// Store is an in-memory scaler projection indexed by portal, kind and name.
// It is safe for concurrent use.
type Store struct {
	mu      sync.RWMutex
	portals map[string]map[viewKey]domainscaler.View
}

var (
	_ domainscaler.Reader = (*Store)(nil)
	_ domainscaler.Writer = (*Store)(nil)
)

// NewStore creates an empty Store.
func NewStore() *Store {
	return &Store{portals: make(map[string]map[viewKey]domainscaler.View)}
}

// Upsert implements domainscaler.Writer.
func (s *Store) Upsert(_ context.Context, view domainscaler.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	bucket, ok := s.portals[view.Portal]
	if !ok {
		bucket = make(map[viewKey]domainscaler.View)
		s.portals[view.Portal] = bucket
	}
	bucket[viewKey{Kind: view.Kind, Name: view.Name}] = view
	return nil
}

// Delete implements domainscaler.Writer.
func (s *Store) Delete(_ context.Context, portal, kind, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.deleteLocked(portal, kind, name)
	return nil
}

// DeleteKindName implements domainscaler.Writer. It removes kind/name from
// every portal, including slices written by ReplacePortal.
func (s *Store) DeleteKindName(_ context.Context, kind, name string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for portal := range s.portals {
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

// ReplacePortal implements domainscaler.Writer. It replaces every view of the
// portal with views. Each view is stored under the given portal.
func (s *Store) ReplacePortal(_ context.Context, portal string, views []domainscaler.View) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(views) == 0 {
		delete(s.portals, portal)
		return nil
	}
	bucket := make(map[viewKey]domainscaler.View, len(views))
	for _, v := range views {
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
	return nil
}

// List implements domainscaler.Reader. Views are sorted by kind then name.
func (s *Store) List(_ context.Context, portal string) ([]domainscaler.View, error) {
	s.mu.RLock()
	bucket := s.portals[portal]
	out := make([]domainscaler.View, 0, len(bucket))
	for _, v := range bucket {
		out = append(out, v)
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
