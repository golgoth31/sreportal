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

package adapter

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	v1alpha2 "github.com/golgoth31/sreportal/api/v1alpha2"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
)

const (
	tBookmarkHTTPS = "https"
	tBookmarkVault = "vault"
	tBookmarkUI    = "/ui"
)

var _ = Describe("bookmark spec mapping", func() {
	It("returns nil when bookmark is not opted in", func() {
		spec, warnings := BookmarkSpecFromLabels(map[string]string{
			BookmarkIconAnnotationKey: "grafana",
		}, "grafana.example.com", "A")
		Expect(spec).To(BeNil())
		Expect(warnings).To(BeEmpty())
		Expect(BookmarkSpecFromDomain(nil)).To(BeNil())
		bm, _ := BookmarkFromSpec(nil, "grafana.example.com", "A")
		Expect(bm).To(BeNil())
		bm, _ = BookmarkFromSpec(&v1alpha2.BookmarkSpec{Enabled: false}, "grafana.example.com", "A")
		Expect(bm).To(BeNil())
		labels, _ := BookmarkLabelsFromSpec(nil, "grafana.example.com", "A")
		Expect(labels).To(BeNil())
	})

	It("returns warnings for invalid annotation values", func() {
		spec, warnings := BookmarkSpecFromLabels(map[string]string{
			BookmarkAnnotationKey:     annotationValueTrue,
			BookmarkPortAnnotationKey: "abc",
		}, "grafana.example.com", "A")
		Expect(spec).NotTo(BeNil())
		Expect(spec.Port).To(BeZero())
		Expect(warnings).To(ConsistOf(ContainSubstring("port")))
	})

	It("returns warnings for invalid manual spec values", func() {
		spec := &v1alpha2.BookmarkSpec{Enabled: true, Path: "ui", Icon: "Vault!"}
		bm, warnings := BookmarkFromSpec(spec, "vault.example.com", "A")
		Expect(bm).To(Equal(&domaindns.Bookmark{Scheme: tBookmarkHTTPS, Path: "/"}))
		Expect(warnings).To(HaveLen(2))
		_, labelWarnings := BookmarkLabelsFromSpec(spec, "vault.example.com", "A")
		Expect(labelWarnings).To(Equal(warnings))
	})

	It("maps opted-in labels onto a bookmark spec", func() {
		spec, warnings := BookmarkSpecFromLabels(map[string]string{
			BookmarkAnnotationKey:       annotationValueTrue,
			BookmarkSchemeAnnotationKey: "http",
			BookmarkPortAnnotationKey:   "9090",
			BookmarkPathAnnotationKey:   "/graph",
			BookmarkIconAnnotationKey:   "prometheus",
		}, "prometheus.example.com", "A")

		Expect(spec).To(Equal(&v1alpha2.BookmarkSpec{
			Enabled: true,
			Scheme:  "http",
			Port:    9090,
			Path:    "/graph",
			Icon:    "prometheus",
		}))
		Expect(warnings).To(BeEmpty())
	})

	It("rebuilds domain bookmarks and labels from a CRD spec", func() {
		spec := &v1alpha2.BookmarkSpec{
			Enabled: true,
			Scheme:  tBookmarkHTTPS,
			Port:    8200,
			Path:    tBookmarkUI,
			Icon:    tBookmarkVault,
		}

		bm, warnings := BookmarkFromSpec(spec, "vault.example.com", "A")
		Expect(warnings).To(BeEmpty())
		Expect(bm).To(Equal(&domaindns.Bookmark{
			Scheme: tBookmarkHTTPS,
			Port:   8200,
			Path:   tBookmarkUI,
			Icon:   tBookmarkVault,
		}))
		labels, _ := BookmarkLabelsFromSpec(spec, "vault.example.com", "A")
		Expect(labels).To(Equal(map[string]string{
			BookmarkAnnotationKey:     annotationValueTrue,
			BookmarkPortAnnotationKey: "8200",
			BookmarkPathAnnotationKey: tBookmarkUI,
			BookmarkIconAnnotationKey: tBookmarkVault,
		}))
	})

	It("ignores TXT records even when the spec is enabled", func() {
		bm, _ := BookmarkFromSpec(&v1alpha2.BookmarkSpec{Enabled: true}, "txt.example.com", "TXT")
		Expect(bm).To(BeNil())
	})
})
