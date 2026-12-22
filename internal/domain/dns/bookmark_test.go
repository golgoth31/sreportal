package dns_test

import (
	"strings"
	"testing"

	dns "github.com/golgoth31/sreportal/internal/domain/dns"
)

const (
	bookmarkTrue   = "true"
	bookmarkHTTPS  = "https"
	bookmarkHTTP   = "http"
	bookmarkAppURL = "https://app.example.com/"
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
	if got.URL("app.example.com") != bookmarkAppURL {
		t.Fatalf("URL = %q", got.URL("app.example.com"))
	}
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
}

func TestParseBookmark_CustomSchemePortPathIcon(t *testing.T) {
	got, _ := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey:       bookmarkTrue,
		dns.BookmarkSchemeAnnotationKey: bookmarkHTTP,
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
		dns.BookmarkSchemeAnnotationKey: bookmarkHTTP,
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
	for i, field := range []string{"scheme", "port", "path", "icon"} {
		if !strings.Contains(warnings[i], field) || !strings.Contains(warnings[i], "app.example.com") {
			t.Fatalf("warnings[%d] = %q, want mention of %s and fqdn", i, warnings[i], field)
		}
	}
}

func TestParseBookmark_NonTrueOptInWarns(t *testing.T) {
	for _, v := range []string{"True", "yes", "1", " true", ""} {
		got, warnings := dns.ParseBookmark(map[string]string{
			dns.BookmarkAnnotationKey: v,
		}, "app.example.com", "A")
		if got != nil {
			t.Fatalf("ParseBookmark(%q) = %+v, want nil", v, got)
		}
		if len(warnings) != 1 {
			t.Fatalf("ParseBookmark(%q) warnings = %v, want 1", v, warnings)
		}
	}
}

func TestParseBookmark_TXTWarns(t *testing.T) {
	_, warnings := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey: bookmarkTrue,
	}, "txt.example.com", "TXT")
	if len(warnings) != 1 {
		t.Fatalf("warnings = %v, want 1", warnings)
	}
}

func TestParseBookmark_Normalizes(t *testing.T) {
	got, warnings := dns.ParseBookmark(map[string]string{
		dns.BookmarkAnnotationKey:       bookmarkTrue,
		dns.BookmarkSchemeAnnotationKey: "HTTPS",
		dns.BookmarkPortAnnotationKey:   " 8443 ",
		dns.BookmarkIconAnnotationKey:   "Grafana",
	}, "app.example.com", "A")
	if len(warnings) != 0 {
		t.Fatalf("warnings = %v, want none", warnings)
	}
	if got.Scheme != bookmarkHTTPS || got.Port != 8443 || got.Icon != "grafana" {
		t.Fatalf("normalized = %+v", got)
	}
}

func TestParseBookmark_PortEdgeCases(t *testing.T) {
	cases := map[string]int{"8443abc": 1, "-1": 1, "0": 0, "65536": 1}
	for raw, wantWarnings := range cases {
		got, warnings := dns.ParseBookmark(map[string]string{
			dns.BookmarkAnnotationKey:     bookmarkTrue,
			dns.BookmarkPortAnnotationKey: raw,
		}, "app.example.com", "A")
		if got.Port != 0 {
			t.Fatalf("port %q: Port = %d, want 0", raw, got.Port)
		}
		if len(warnings) != wantWarnings {
			t.Fatalf("port %q: warnings = %v, want %d", raw, warnings, wantWarnings)
		}
	}
}

func TestNewBookmark_PathEdgeCases(t *testing.T) {
	cases := []struct {
		path, wantURL string
		warn          bool
	}{
		{"/x?q=1#f", "https://app.example.com/x?q=1#f", false},
		{"//other.host", "https://app.example.com//other.host", false},
		{"/a\nb", bookmarkAppURL, true},
		{"/a\tb", bookmarkAppURL, true},
	}
	for _, tc := range cases {
		got, warnings := dns.NewBookmark("", 0, tc.path, "", "app.example.com")
		if url := got.URL("app.example.com"); url != tc.wantURL {
			t.Fatalf("path %q: URL = %q, want %q", tc.path, url, tc.wantURL)
		}
		if (len(warnings) > 0) != tc.warn {
			t.Fatalf("path %q: warnings = %v, want warn=%v", tc.path, warnings, tc.warn)
		}
	}
}

func TestNewBookmark_IconTooLong(t *testing.T) {
	got, warnings := dns.NewBookmark("", 0, "", strings.Repeat("a", 129), "app.example.com")
	if got.Icon != "" || len(warnings) != 1 {
		t.Fatalf("icon = %q, warnings = %v", got.Icon, warnings)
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

func TestBookmarkLabels_RoundTripHTTP(t *testing.T) {
	original := &dns.Bookmark{Scheme: bookmarkHTTP, Port: 80, Path: "/", Icon: ""}
	labels := dns.BookmarkLabels(original)
	if labels[dns.BookmarkSchemeAnnotationKey] != bookmarkHTTP {
		t.Fatalf("labels = %v, want http scheme label", labels)
	}
	got, _ := dns.ParseBookmark(labels, "app.example.com", "A")
	if *got != *original {
		t.Fatalf("round-trip = %+v, want %+v", got, original)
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
