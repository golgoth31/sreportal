package scaler

import (
	"context"
	"testing"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

const (
	nameGhost = "ghost"
	nameNew   = "fresh"
	uidOld    = "old"
	uidNew    = "new"
	uidRemote = "remote"
)

// TestStoreRefillReplaysDeleteAfterMark: a delete handled while a refill
// listed its objects must not be undone by the older list.
func TestStoreRefillReplaysDeleteAfterMark(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameGhost})

	mark, _ := s.BeginRefill(ctx, portalMain)
	// The refill lists ghost, then the scaler reconciler handles its
	// delete and a new object, before the refill replaces the bucket.
	snapshot := []domainscaler.View{{Kind: kindK8s, Name: nameGhost}, {Kind: kindK8s, Name: nameShared, UID: uidOld}}
	_ = s.DeleteKindName(ctx, kindK8s, nameGhost, []string{portalMain})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameNew})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameShared, UID: uidNew})
	if err := s.ReplacePortalSince(ctx, portalMain, snapshot, mark); err != nil {
		t.Fatal(err)
	}

	got, _ := s.List(ctx, portalMain)
	if len(got) != 2 || got[0].Name != nameNew || got[1].Name != nameShared || got[1].UID != uidNew {
		t.Fatalf("bucket = %+v, want fresh and the newer shared, no ghost", got)
	}
	if len(s.touched) != 0 || len(s.refilling) != 0 {
		t.Errorf("refill bookkeeping kept: touched=%v refilling=%v", s.touched, s.refilling)
	}
}

// TestStoreWritesBeforeMarkAreNotReplayed: the list taken after the mark
// already holds them.
func TestStoreWritesBeforeMarkAreNotReplayed(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.DeleteKindName(ctx, kindK8s, nameShared, []string{portalMain})
	mark, _ := s.BeginRefill(ctx, portalMain)
	_ = s.ReplacePortalSince(ctx, portalMain, []domainscaler.View{{Kind: kindK8s, Name: nameShared}}, mark)
	if got, _ := s.List(ctx, portalMain); len(got) != 1 {
		t.Fatalf("bucket = %v, want the listed card", names(got))
	}
}

func TestStoreEndRefillStopsRecording(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_, _ = s.BeginRefill(ctx, portalMain)
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameShared})
	_ = s.EndRefill(ctx, portalMain)
	_ = s.DeleteKindName(ctx, kindK8s, nameShared, []string{portalMain})
	if len(s.touched) != 0 || len(s.refilling) != 0 {
		t.Errorf("writes recorded without a refill: touched=%v refilling=%v", s.touched, s.refilling)
	}
}

// TestStoreRemoteBucketIgnoresLocalWrites: a local write decided from a
// stale Portal read cannot mix into a remote mirror.
func TestStoreRemoteBucketIgnoresLocalWrites(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.ReplaceRemote(ctx, portalRemote, []domainscaler.View{{Kind: kindK8s, Name: nameShared, UID: uidRemote}})

	_ = s.Move(ctx, domainscaler.View{Portal: portalRemote, Kind: kindK8s, Name: nameNew}, nil)
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalRemote, Kind: kindK8s, Name: nameShared, UID: "local"})
	_ = s.DeleteKindName(ctx, kindK8s, nameShared, []string{portalRemote})

	got, _ := s.List(ctx, portalRemote)
	if len(got) != 1 || got[0].UID != uidRemote {
		t.Fatalf("remote bucket = %+v, want only the remote card", got)
	}

	// A local replace turns it back into a local bucket.
	_ = s.ReplacePortal(ctx, portalRemote, nil)
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalRemote, Kind: kindK8s, Name: nameNew})
	if got, _ := s.List(ctx, portalRemote); len(got) != 1 || got[0].Name != nameNew {
		t.Fatalf("bucket after local replace = %v, want the local card", names(got))
	}
}
