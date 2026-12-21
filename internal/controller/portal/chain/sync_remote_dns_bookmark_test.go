package chain

import (
	"testing"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
)

func TestFqdnViewsFromRemoteGroups_PreservesBookmark(t *testing.T) {
	views := fqdnViewsFromRemoteGroups([]sreportalv1alpha1.FQDNGroupStatus{
		{
			Name:   "Observability",
			Source: "remote",
			FQDNs: []sreportalv1alpha1.FQDNStatus{
				{
					FQDN:       "grafana.example.com",
					RecordType: "A",
					Bookmark: &sreportalv1alpha1.BookmarkStatus{
						Scheme: "https",
						Port:   8443,
						Path:   "/login",
						Icon:   "grafana",
					},
				},
			},
		},
	}, "prod", "sreportal-system")

	if len(views) != 1 {
		t.Fatalf("views = %d, want 1", len(views))
	}
	if views[0].Bookmark == nil {
		t.Fatal("bookmark missing on remote FQDNView")
	}
	if views[0].Bookmark.Icon != "grafana" || views[0].Bookmark.Port != 8443 {
		t.Fatalf("bookmark = %+v", views[0].Bookmark)
	}
}
