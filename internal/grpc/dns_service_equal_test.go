/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package grpc

import (
	"testing"

	dnsv1 "github.com/golgoth31/sreportal/internal/grpc/gen/sreportal/v1"
)

const (
	tIconGrafana = "grafana"
	tSchemeHTTPS = "https"
)

func TestFqdnEqual_DetectsBookmarkOnlyChanges(t *testing.T) {
	base := func(bm *dnsv1.Bookmark) *dnsv1.FQDN {
		return &dnsv1.FQDN{Name: "grafana.example.com", RecordType: "A", Bookmark: bm}
	}
	grafana := &dnsv1.Bookmark{Scheme: tSchemeHTTPS, Path: "/", Icon: tIconGrafana, Url: "https://grafana.example.com/"}
	other := &dnsv1.Bookmark{Scheme: tSchemeHTTPS, Path: "/login", Icon: tIconGrafana, Url: "https://grafana.example.com/login"}

	if !fqdnEqual(base(grafana), base(&dnsv1.Bookmark{Scheme: tSchemeHTTPS, Path: "/", Icon: tIconGrafana, Url: "https://grafana.example.com/"})) {
		t.Fatal("identical bookmarks must be equal")
	}
	if fqdnEqual(base(grafana), base(other)) {
		t.Fatal("a bookmark path change must be detected")
	}
	if fqdnEqual(base(nil), base(grafana)) {
		t.Fatal("adding a bookmark must be detected")
	}
	if fqdnEqual(base(grafana), base(nil)) {
		t.Fatal("removing a bookmark must be detected")
	}
}
