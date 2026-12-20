package scaler

import (
	"context"
	"sync"
	"testing"
	"time"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

const (
	kindK8s      = "K8s"
	kindGcp      = "Gcp"
	portalMain   = "main"
	portalProd   = "production"
	nameShared   = "shared"
	portalRemote = "remote-eu"
	mutated      = "mutated"
)

func names(views []domainscaler.View) []string {
	out := make([]string, 0, len(views))
	for _, v := range views {
		out = append(out, v.Kind+"/"+v.Name)
	}
	return out
}

func TestStorePortalIsolation(t *testing.T) {
	ctx := context.Background()
	s := NewStore()

	a := domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: "a"}
	b := domainscaler.View{Portal: portalProd, Kind: kindK8s, Name: "b"}
	if err := s.Upsert(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := s.Upsert(ctx, b); err != nil {
		t.Fatal(err)
	}

	got, err := s.List(ctx, portalMain)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].Name != "a" {
		t.Fatalf("main list = %v", names(got))
	}

	if err := s.DeletePortal(ctx, portalMain); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(ctx, portalMain); len(got) != 0 {
		t.Fatalf("main list after delete = %v", names(got))
	}
	if got, _ := s.List(ctx, portalProd); len(got) != 1 || got[0].Name != "b" {
		t.Fatalf("production list = %v", names(got))
	}

	// ReplacePortal replaces only the target portal.
	if err := s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: uidOld}); err != nil {
		t.Fatal(err)
	}
	repl := []domainscaler.View{
		{Portal: portalMain, Kind: kindGcp, Name: "x"},
		{Portal: portalMain, Kind: kindK8s, Name: "y"},
	}
	if err := s.ReplacePortal(ctx, portalMain, repl); err != nil {
		t.Fatal(err)
	}
	got, _ = s.List(ctx, portalMain)
	if len(got) != 2 || got[0].Name != "x" || got[1].Name != "y" {
		t.Fatalf("main after replace (sorted by kind then name) = %v", names(got))
	}
	if got, _ := s.List(ctx, portalProd); len(got) != 1 {
		t.Fatalf("production touched by replace: %v", names(got))
	}
}

func TestStoreDeleteAndUpsertOverwrite(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: "a", UID: "1"})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: "a", UID: "2"})
	got, _ := s.List(ctx, portalMain)
	if len(got) != 1 || got[0].UID != "2" {
		t.Fatalf("overwrite failed: %+v", got)
	}
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindGcp, Name: "a"})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: "0"})
	got, _ = s.List(ctx, portalMain)
	if len(got) != 3 || got[0].Kind != kindGcp || got[1].Name != "0" || got[2].Name != "a" {
		t.Fatalf("sort order = %v", names(got))
	}
	if err := s.DeleteKindName(ctx, kindK8s, "a", []string{portalMain}); err != nil {
		t.Fatal(err)
	}
	got, _ = s.List(ctx, portalMain)
	if len(got) != 2 {
		t.Fatalf("delete failed: %v", names(got))
	}
	if err := s.DeleteKindName(ctx, kindK8s, "a", []string{"missing"}); err != nil {
		t.Fatal(err)
	}
}

func TestStoreDeleteKindNameOnlyListedPortals(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameShared})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalProd, Kind: kindGcp, Name: nameShared})
	// A remote bucket written by ReplacePortal.
	_ = s.ReplacePortal(ctx, portalRemote, []domainscaler.View{{Kind: kindK8s, Name: nameShared}})

	if err := s.DeleteKindName(ctx, kindK8s, nameShared, []string{portalMain, portalProd}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(ctx, portalMain); len(got) != 0 {
		t.Fatalf("main after DeleteKindName = %v", names(got))
	}
	if got, _ := s.List(ctx, portalProd); len(got) != 1 || got[0].Kind != kindGcp {
		t.Fatalf("production after DeleteKindName = %v", names(got))
	}
	if got, _ := s.List(ctx, portalRemote); len(got) != 1 {
		t.Fatalf("remote bucket touched by DeleteKindName = %v", names(got))
	}
}

func TestStoreMoveIsScopedAndAtomic(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameShared, UID: uidOld})
	_ = s.ReplacePortal(ctx, portalRemote, []domainscaler.View{{Kind: kindK8s, Name: nameShared, UID: uidRemote}})

	moved := domainscaler.View{Portal: portalProd, Kind: kindK8s, Name: nameShared, UID: uidNew}
	if err := s.Move(ctx, moved, []string{portalMain, portalProd}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(ctx, portalMain); len(got) != 0 {
		t.Fatalf("main after Move = %v", names(got))
	}
	if got, _ := s.List(ctx, portalProd); len(got) != 1 || got[0].UID != uidNew {
		t.Fatalf("production after Move = %+v", got)
	}
	if got, _ := s.List(ctx, portalRemote); len(got) != 1 || got[0].UID != uidRemote {
		t.Fatalf("remote after Move = %+v", got)
	}

	// Moving onto the same portal keeps the view.
	moved.UID = "newer"
	if err := s.Move(ctx, moved, []string{portalProd}); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(ctx, portalProd); len(got) != 1 || got[0].UID != "newer" {
		t.Fatalf("production after same-portal Move = %+v", got)
	}

	// Concurrent moves and reads keep exactly one copy across the local
	// buckets (run with -race).
	var wg sync.WaitGroup
	for i := range 4 {
		wg.Go(func() {
			for j := range 50 {
				v := moved
				v.Portal = portalMain
				if (i+j)%2 == 0 {
					v.Portal = portalProd
				}
				_ = s.Move(ctx, v, []string{portalMain, portalProd})
				_, _ = s.List(ctx, v.Portal)
			}
		})
	}
	wg.Wait()
	total := 0
	for _, p := range []string{portalMain, portalProd} {
		got, _ := s.List(ctx, p)
		total += len(got)
	}
	if total != 1 {
		t.Fatalf("view count across local buckets = %d, want 1", total)
	}
}

func TestStoreRejectsEmptyKey(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	for _, v := range []domainscaler.View{
		{Kind: kindK8s, Name: "a"},
		{Portal: portalMain, Name: "a"},
		{Portal: portalMain, Kind: kindK8s},
	} {
		if err := s.Upsert(ctx, v); err == nil {
			t.Errorf("Upsert(%+v) = nil, want error", v)
		}
		if err := s.Move(ctx, v, []string{portalMain}); err == nil {
			t.Errorf("Move(%+v) = nil, want error", v)
		}
	}
}

func TestStoreClonesOnWriteAndRead(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	v := domainscaler.View{
		Portal:  portalMain,
		Kind:    "Flow",
		Name:    "a",
		Periods: []domainscaler.PeriodWindow{{Name: "p", Days: []string{"mon"}}},
		Failed:  []domainscaler.ResourceResult{{Name: "x"}},
		Steps:   []domainscaler.Step{{Name: "s", Failed: []domainscaler.ResourceResult{{Name: "y"}}}},
	}
	if err := s.Upsert(ctx, v); err != nil {
		t.Fatal(err)
	}
	v.Periods[0].Days[0] = "tue"
	v.Failed[0].Name = mutated

	got, _ := s.List(ctx, portalMain)
	got[0].Steps[0].Failed[0].Name = mutated
	got[0].Periods[0].Name = mutated

	again, _ := s.List(ctx, portalMain)
	if again[0].Periods[0].Days[0] != "mon" || again[0].Failed[0].Name != "x" {
		t.Fatalf("store shares slices with the writer: %+v", again[0])
	}
	if again[0].Steps[0].Failed[0].Name != "y" || again[0].Periods[0].Name != "p" {
		t.Fatalf("store shares slices with readers: %+v", again[0])
	}

	repl := []domainscaler.View{{Kind: kindK8s, Name: "b", Failed: []domainscaler.ResourceResult{{Name: "z"}}}}
	_ = s.ReplacePortal(ctx, portalProd, repl)
	repl[0].Failed[0].Name = mutated
	if got, _ := s.List(ctx, portalProd); got[0].Failed[0].Name != "z" || got[0].Portal != portalProd {
		t.Fatalf("ReplacePortal shares slices or kept the portal: %+v", got[0])
	}
}

func TestStoreSyncState(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	if got, _ := s.SyncState(ctx, portalMain); got != (domainscaler.SyncState{}) {
		t.Fatalf("SyncState of unknown portal = %+v, want zero", got)
	}
	when := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	_ = s.RecordSync(ctx, portalMain, domainscaler.SyncState{LastSynced: when, Error: "boom"})
	_ = s.ReplacePortal(ctx, portalMain, nil)
	got, _ := s.SyncState(ctx, portalMain)
	if !got.LastSynced.Equal(when) || got.Error != "boom" {
		t.Fatalf("SyncState after ReplacePortal = %+v, want kept", got)
	}
	_ = s.DeletePortal(ctx, portalMain)
	if got, _ := s.SyncState(ctx, portalMain); got != (domainscaler.SyncState{}) {
		t.Fatalf("SyncState after DeletePortal = %+v, want zero", got)
	}
}

// A write decided from a stale Portal read must not bring back a bucket that
// DeletePortal purged; ReplacePortal, run by the Portal chain when the
// feature is on again, reopens it.
func TestStoreDeletePortalClosesBucketUntilReplace(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	a := domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: "a"}
	_ = s.Upsert(ctx, a)
	_ = s.DeletePortal(ctx, portalMain)

	if err := s.Move(ctx, a, []string{portalMain, portalProd}); err != nil {
		t.Fatalf("Move: %v", err)
	}
	if err := s.Upsert(ctx, a); err != nil {
		t.Fatalf("Upsert: %v", err)
	}
	if got, _ := s.List(ctx, portalMain); len(got) != 0 {
		t.Fatalf("purged bucket = %+v, want empty", got)
	}

	// Other portals stay open.
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalProd, Kind: kindK8s, Name: "b"})
	if got, _ := s.List(ctx, portalProd); len(got) != 1 {
		t.Fatalf("open bucket = %+v, want one card", got)
	}

	_ = s.ReplacePortal(ctx, portalMain, nil)
	_ = s.Upsert(ctx, a)
	if got, _ := s.List(ctx, portalMain); len(got) != 1 {
		t.Fatalf("bucket after ReplacePortal = %+v, want reopened", got)
	}
}
