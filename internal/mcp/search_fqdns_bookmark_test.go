package mcp

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
	dnsstore "github.com/golgoth31/sreportal/internal/readstore/dns"
)

func TestSearchFQDNs_IncludesBookmark(t *testing.T) {
	store := dnsstore.NewFQDNStore()
	ctx := context.Background()
	if err := store.Replace(ctx, "default/dns", "main", []domaindns.FQDNView{
		{
			Name: "grafana.example.com", Source: domaindns.SourceExternalDNS,
			Groups: []string{"Observability"}, RecordType: "A",
			Targets: []string{"10.0.0.1"}, LastSeen: time.Now(),
			Portals: []string{portalMain}, Namespace: nsDefault,
			Bookmark: &domaindns.Bookmark{Scheme: "https", Path: "/", Icon: "grafana"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	server := newTestServer(Readers{FQDN: store, Portal: emptyPortalStore()})
	result, err := server.handleSearchFQDNs(ctx, newCallToolRequest(toolSearchFQDNs, map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	text := extractTextContent(result)
	jsonStart := strings.Index(text, "{")
	if jsonStart < 0 {
		t.Fatalf("no JSON in %q", text)
	}
	var page struct {
		Items []FQDNResult `json:"items"`
	}
	if err := json.Unmarshal([]byte(text[jsonStart:]), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("results = %d, want 1", len(page.Items))
	}
	if page.Items[0].Bookmark == nil || page.Items[0].Bookmark.Icon != "grafana" {
		t.Fatalf("bookmark = %+v", page.Items[0].Bookmark)
	}
	if page.Items[0].Bookmark.URL != "https://grafana.example.com/" {
		t.Fatalf("url = %q", page.Items[0].Bookmark.URL)
	}
}
