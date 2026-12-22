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
			Portals: []string{"main"}, Namespace: "default",
			Bookmark: &domaindns.Bookmark{Scheme: "https", Path: "/", Icon: "grafana"},
		},
	}); err != nil {
		t.Fatal(err)
	}

	server := NewDNSServer(store, emptyPortalStore())
	result, err := server.handleSearchFQDNs(ctx, newCallToolRequest("search_fqdns", map[string]any{}))
	if err != nil {
		t.Fatal(err)
	}
	text := extractTextContent(result)
	jsonStart := strings.Index(text, "[")
	if jsonStart < 0 {
		t.Fatalf("no JSON in %q", text)
	}
	var results []FQDNResult
	if err := json.Unmarshal([]byte(text[jsonStart:]), &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Fatalf("results = %d, want 1", len(results))
	}
	if results[0].Bookmark == nil || results[0].Bookmark.Icon != "grafana" {
		t.Fatalf("bookmark = %+v", results[0].Bookmark)
	}
	if results[0].Bookmark.URL != "https://grafana.example.com/" {
		t.Fatalf("url = %q", results[0].Bookmark.URL)
	}
}
