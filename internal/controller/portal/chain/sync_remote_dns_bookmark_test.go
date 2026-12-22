package chain

import (
	"testing"

	sreportalv1alpha1 "github.com/golgoth31/sreportal/api/v1alpha1"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
)

const tSchemeHTTPS = "https"

func TestFqdnViewsFromRemoteGroups_PreservesBookmark(t *testing.T) {
	views, warnings := fqdnViewsFromRemoteGroups([]sreportalv1alpha1.FQDNGroupStatus{
		{
			Name:   "Observability",
			Source: "remote",
			FQDNs: []sreportalv1alpha1.FQDNStatus{
				{
					FQDN:       "grafana.example.com",
					RecordType: "A",
					Bookmark: &sreportalv1alpha1.BookmarkStatus{
						Scheme: tSchemeHTTPS,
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
	want := domaindns.Bookmark{Scheme: tSchemeHTTPS, Port: 8443, Path: "/login", Icon: "grafana"}
	if *views[0].Bookmark != want {
		t.Fatalf("bookmark = %+v, want %+v", views[0].Bookmark, want)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

func TestFqdnViewsFromRemoteGroups_SanitizesUntrustedBookmark(t *testing.T) {
	views, warnings := fqdnViewsFromRemoteGroups([]sreportalv1alpha1.FQDNGroupStatus{
		{
			Name:   "Observability",
			Source: "remote",
			FQDNs: []sreportalv1alpha1.FQDNStatus{
				{
					FQDN:       "evil.example.com",
					RecordType: "A",
					Bookmark: &sreportalv1alpha1.BookmarkStatus{
						Scheme: "javascript",
						Port:   99999,
						Path:   "/\nalert(1)",
						Icon:   "../../x",
					},
				},
				{
					FQDN:       "txt.example.com",
					RecordType: "TXT",
					Bookmark:   &sreportalv1alpha1.BookmarkStatus{Scheme: tSchemeHTTPS},
				},
			},
		},
	}, "prod", "sreportal-system")

	byName := map[string]domaindns.FQDNView{}
	for _, v := range views {
		byName[v.Name] = v
	}
	evil := byName["evil.example.com"]
	if evil.Bookmark == nil {
		t.Fatal("bookmark missing on remote FQDNView")
	}
	want := domaindns.Bookmark{Scheme: tSchemeHTTPS, Path: "/"}
	if *evil.Bookmark != want {
		t.Fatalf("bookmark = %+v, want %+v", evil.Bookmark, want)
	}
	if got := evil.Bookmark.URL(evil.Name); got != "https://evil.example.com/" {
		t.Fatalf("URL = %q", got)
	}
	if len(warnings) != 4 {
		t.Fatalf("warnings = %v, want 4 (scheme, port, path, icon)", warnings)
	}
	if byName["txt.example.com"].Bookmark != nil {
		t.Fatal("TXT record must not carry a remote bookmark")
	}
}
