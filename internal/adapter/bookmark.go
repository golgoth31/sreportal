package adapter

import (
	v1alpha2 "github.com/golgoth31/sreportal/api/v1alpha2"
	domaindns "github.com/golgoth31/sreportal/internal/domain/dns"
)

// BookmarkSpecFromLabels parses endpoint labels into a DNSRecord bookmark spec.
// Returns nil when the endpoint is not opted in.
func BookmarkSpecFromLabels(labels map[string]string, fqdn, recordType string) *v1alpha2.BookmarkSpec {
	bm, _ := domaindns.ParseBookmark(labels, fqdn, recordType)
	return BookmarkSpecFromDomain(bm)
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
// Invalid optional values fall back to defaults.
func BookmarkFromSpec(spec *v1alpha2.BookmarkSpec, fqdn, recordType string) *domaindns.Bookmark {
	if spec == nil || !spec.Enabled || recordType == "TXT" {
		return nil
	}
	bm, _ := domaindns.NewBookmark(spec.Scheme, int(spec.Port), spec.Path, spec.Icon, fqdn)
	return bm
}

// BookmarkLabelsFromSpec encodes a CRD bookmark spec as endpoint labels.
func BookmarkLabelsFromSpec(spec *v1alpha2.BookmarkSpec, fqdn, recordType string) map[string]string {
	return domaindns.BookmarkLabels(BookmarkFromSpec(spec, fqdn, recordType))
}
