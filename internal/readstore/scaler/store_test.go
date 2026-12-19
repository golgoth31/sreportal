package scaler

import (
	"context"
	"testing"

	domainscaler "github.com/golgoth31/sreportal/internal/domain/scaler"
)

const (
	kindK8s    = "K8s"
	kindGcp    = "Gcp"
	portalMain = "main"
	portalProd = "production"
	nameShared = "shared"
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
	if err := s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: "old"}); err != nil {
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
	if err := s.Delete(ctx, portalMain, kindK8s, "a"); err != nil {
		t.Fatal(err)
	}
	got, _ = s.List(ctx, portalMain)
	if len(got) != 2 {
		t.Fatalf("delete failed: %v", names(got))
	}
	if err := s.Delete(ctx, "missing", kindK8s, "a"); err != nil {
		t.Fatal(err)
	}
}

func TestStoreDeleteKindNameAcrossPortals(t *testing.T) {
	ctx := context.Background()
	s := NewStore()
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalMain, Kind: kindK8s, Name: nameShared})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalProd, Kind: kindK8s, Name: nameShared})
	_ = s.Upsert(ctx, domainscaler.View{Portal: portalProd, Kind: kindGcp, Name: nameShared})

	if err := s.DeleteKindName(ctx, kindK8s, nameShared); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.List(ctx, portalMain); len(got) != 0 {
		t.Fatalf("main after DeleteKindName = %v", names(got))
	}
	got, _ := s.List(ctx, portalProd)
	if len(got) != 1 || got[0].Kind != kindGcp {
		t.Fatalf("production after DeleteKindName = %v", names(got))
	}
}
