package dns_test

import (
	"testing"

	dns "github.com/golgoth31/sreportal/internal/domain/dns"
)

const (
	bookmarkTrue  = "true"
	bookmarkHTTPS = "https"
)

func TestParseBookmark_RequiresExplicitTrue(t *testing.T) {
	got, warnings := dns.ParseBookmark(map[string]string{
		dns.BookmarkIconAnnotationKey: "grafana",
	}, "grafana.example.com", "A")
	if got != nil {
		t.Fatalf("ParseBookmark without bookmark=true = %+v, want nil", got)
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

func TestParseBookmark_DefaultsWhenEnabled(t *testing.T) {
	got, warnings := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey: bookmarkTrue,
	}, "app.example.com", "A")
	if got == nil {
		t.Fatal("ParseBookmark returned nil, want bookmark")
	}
	if got.Scheme != bookmarkHTTPS || got.Port != 0 || got.Path != "/" || got.Icon != "" {
		t.Fatalf("defaults = %+v", got)
	}
	if got.URL("app.example.com") != "https://app.example.com/" {
		t.Fatalf("URL = %q", got.URL("app.example.com"))
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

func TestParseBookmark_CustomSchemePortPathIcon(t *testing.T) {
	got, _ := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey:       bookmarkTrue,
		dns.BookmarkSchemeAnnotationKey: "http",
		dns.BookmarkPortAnnotationKey:   "9090",
		dns.BookmarkPathAnnotationKey:   "/graph",
		dns.BookmarkIconAnnotationKey:   "prometheus",
	}, "prometheus.example.com", "CNAME")
	if got == nil {
		t.Fatal("ParseBookmark returned nil")
	}
	if got.URL("prometheus.example.com") != "http://prometheus.example.com:9090/graph" {
		t.Fatalf("URL = %q", got.URL("prometheus.example.com"))
	}
	if got.Icon != "prometheus" {
		t.Fatalf("Icon = %q", got.Icon)
	}
}

func TestParseBookmark_OmitsDefaultPorts(t *testing.T) {
	httpsBM, _ := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey:     bookmarkTrue,
		dns.BookmarkPortAnnotationKey: "443",
	}, "grafana.example.com", "A")
	if httpsBM.URL("grafana.example.com") != "https://grafana.example.com/" {
		t.Fatalf("https default port URL = %q", httpsBM.URL("grafana.example.com"))
	}

	httpBM, _ := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey:       bookmarkTrue,
		dns.BookmarkSchemeAnnotationKey: "http",
		dns.BookmarkPortAnnotationKey:   "80",
	}, "app.example.com", "AAAA")
	if httpBM.URL("app.example.com") != "http://app.example.com/" {
		t.Fatalf("http default port URL = %q", httpBM.URL("app.example.com"))
	}
}

func TestParseBookmark_InvalidValuesFallBackAndWarn(t *testing.T) {
	got, warnings := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey:       bookmarkTrue,
		dns.BookmarkSchemeAnnotationKey: "ftp",
		dns.BookmarkPortAnnotationKey:   "99999",
		dns.BookmarkPathAnnotationKey:   "login",
		dns.BookmarkIconAnnotationKey:   "Grafana!",
	}, "app.example.com", "A")
	if got == nil {
		t.Fatal("invalid values should still produce a bookmark")
	}
	if got.Scheme != bookmarkHTTPS || got.Port != 0 || got.Path != "/" || got.Icon != "" {
		t.Fatalf("sanitized = %+v", got)
	}
	if len(warnings) != 4 {
		t.Fatalf("warnings = %v, want 4", warnings)
	}
}

func TestParseBookmark_TXTIsNotBookmarkable(t *testing.T) {
	got, _ := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey: bookmarkTrue,
	}, "txt.example.com", "TXT")
	if got != nil {
		t.Fatalf("TXT bookmark = %+v, want nil", got)
	}
}

func TestBookmarkLabels_RoundTrip(t *testing.T) {
	original := &dns.Bookmark{Scheme: bookmarkHTTPS, Port: 8200, Path: "/ui", Icon: "vault"}
	labels := dns.BookmarkLabels(original)
	got, _ := dns.ParseBookmark(labels, "vault.example.com", "A")
	if got == nil {
		t.Fatal("round-trip returned nil")
	}
	if *got != *original {
		t.Fatalf("round-trip = %+v, want %+v", got, original)
	}
}
