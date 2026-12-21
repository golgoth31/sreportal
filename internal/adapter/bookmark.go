package adapter

import (
	"strconv"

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
	if spec == nil || !spec.Enabled {
		return nil
	}
	labels := map[string]string{domaindns.BookmarkAnnotationKey: "true"}
	if spec.Scheme != "" {
		labels[domaindns.BookmarkSchemeAnnotationKey] = spec.Scheme
	}
	if spec.Port != 0 {
		labels[domaindns.BookmarkPortAnnotationKey] = strconv.Itoa(int(spec.Port))
	}
	if spec.Path != "" {
		labels[domaindns.BookmarkPathAnnotationKey] = spec.Path
	}
	if spec.Icon != "" {
		labels[domaindns.BookmarkIconAnnotationKey] = spec.Icon
	}
	bm, _ := domaindns.ParseBookmark(labels, fqdn, recordType)
	return bm
}

// BookmarkLabelsFromSpec encodes a CRD bookmark spec as endpoint labels.
func BookmarkLabelsFromSpec(spec *v1alpha2.BookmarkSpec, fqdn, recordType string) map[string]string {
	return domaindns.BookmarkLabels(BookmarkFromSpec(spec, fqdn, recordType))
}
