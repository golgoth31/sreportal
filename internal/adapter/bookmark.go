package adapter

import (
	v1alpha2 "github.com/golgoth31/sreportal/api/v1alpha2"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
)

// BookmarkSpecFromLabels parses endpoint labels into a DNSRecord bookmark spec.
// The spec is nil when the endpoint is not opted in or is a TXT record.
// Warnings describe ignored or invalid annotation values; callers log them.
func BookmarkSpecFromLabels(labels map[string]string, fqdn, recordType string) (*v1alpha2.BookmarkSpec, []string) {
	bm, warnings := domaindns.ParseBookmark(labels, fqdn, recordType)
	return BookmarkSpecFromDomain(bm), warnings
}

// BookmarkSpecFromDomain converts a domain bookmark into the CRD spec.
func BookmarkSpecFromDomain(bm *domaindns.Bookmark) *v1alpha2.BookmarkSpec {
	if bm == nil {
		return nil
	}
	return &v1alpha2.BookmarkSpec{
		Enabled: true,
		Scheme:  bm.Scheme,
		Port:    int32(bm.Port),
		Path:    bm.Path,
		Icon:    bm.Icon,
	}
}

// BookmarkFromSpec converts a CRD bookmark spec into a domain bookmark.
// Invalid optional values fall back to defaults and produce warnings;
// callers log them.
func BookmarkFromSpec(spec *v1alpha2.BookmarkSpec, fqdn, recordType string) (*domaindns.Bookmark, []string) {
	if spec == nil || !spec.Enabled || recordType == "TXT" {
		return nil, nil
	}
	return domaindns.NewBookmark(spec.Scheme, int(spec.Port), spec.Path, spec.Icon, fqdn)
}

// BookmarkLabelsFromSpec encodes a CRD bookmark spec as endpoint labels.
// Warnings are those of BookmarkFromSpec.
func BookmarkLabelsFromSpec(spec *v1alpha2.BookmarkSpec, fqdn, recordType string) (map[string]string, []string) {
	bm, warnings := BookmarkFromSpec(spec, fqdn, recordType)
	return domaindns.BookmarkLabels(bm), warnings
}
