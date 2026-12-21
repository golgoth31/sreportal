package dns

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

const (
	// BookmarkAnnotationKey opts an FQDN into the DNS Links bookmark cards.
	BookmarkAnnotationKey = "sreportal.io/bookmark"
	// BookmarkSchemeAnnotationKey sets the bookmark URL scheme (http or https).
	BookmarkSchemeAnnotationKey = "sreportal.io/bookmark-scheme"
	// BookmarkPortAnnotationKey sets the bookmark URL port.
	BookmarkPortAnnotationKey = "sreportal.io/bookmark-port"
	// BookmarkPathAnnotationKey sets the bookmark URL path.
	BookmarkPathAnnotationKey = "sreportal.io/bookmark-path"
	// BookmarkIconAnnotationKey sets the selfh.st icon slug.
	BookmarkIconAnnotationKey = "sreportal.io/bookmark-icon"

	bookmarkValueTrue   = "true"
	defaultBookmarkPath = "/"
	schemeHTTPS         = "https"
	schemeHTTP          = "http"
	defaultHTTPSPort    = 443
	defaultHTTPPort     = 80
)

var bookmarkIconRe = regexp.MustCompile(`^[a-z0-9._-]+$`)

// Bookmark is a sanitized HTTP(S) shortcut for an FQDN.
type Bookmark struct {
	Scheme string
	Port   int
	Path   string
	Icon   string
}

// ParseBookmark reads bookmark annotations from endpoint labels.
// It returns nil when the FQDN is not opted in, or when the record type is TXT.
// Invalid optional values fall back to defaults and produce warnings.
func ParseBookmark(labels map[string]string, fqdn, recordType string) (*Bookmark, []string) {
	if recordType == "TXT" {
		return nil, nil
	}
	if labels[BookmarkAnnotationKey] != bookmarkValueTrue {
		return nil, nil
	}

	bm := &Bookmark{
		Scheme: schemeHTTPS,
		Path:   defaultBookmarkPath,
	}
	var warnings []string

	if raw := strings.TrimSpace(labels[BookmarkSchemeAnnotationKey]); raw != "" {
		scheme := strings.ToLower(raw)
		if scheme == schemeHTTP || scheme == schemeHTTPS {
			bm.Scheme = scheme
		} else {
			warnings = append(warnings, fmt.Sprintf("invalid bookmark scheme %q on %s", raw, fqdn))
		}
	}

	if raw := strings.TrimSpace(labels[BookmarkPortAnnotationKey]); raw != "" {
		port, err := strconv.Atoi(raw)
		if err != nil || port < 1 || port > 65535 {
			warnings = append(warnings, fmt.Sprintf("invalid bookmark port %q on %s", raw, fqdn))
		} else {
			bm.Port = port
		}
	}

	if raw := strings.TrimSpace(labels[BookmarkPathAnnotationKey]); raw != "" {
		if strings.HasPrefix(raw, "/") {
			bm.Path = raw
		} else {
			warnings = append(warnings, fmt.Sprintf("invalid bookmark path %q on %s", raw, fqdn))
		}
	}

	if raw := strings.TrimSpace(labels[BookmarkIconAnnotationKey]); raw != "" {
		icon := strings.ToLower(raw)
		if bookmarkIconRe.MatchString(icon) {
			bm.Icon = icon
		} else {
			warnings = append(warnings, fmt.Sprintf("invalid bookmark icon %q on %s", raw, fqdn))
		}
	}

	return bm, warnings
}

// BookmarkLabels encodes a bookmark as the annotation/label map used on endpoints.
func BookmarkLabels(bm *Bookmark) map[string]string {
	if bm == nil {
		return nil
	}
	labels := map[string]string{BookmarkAnnotationKey: bookmarkValueTrue}
	if bm.Scheme != "" && bm.Scheme != schemeHTTPS {
		labels[BookmarkSchemeAnnotationKey] = bm.Scheme
	}
	if bm.Port != 0 {
		labels[BookmarkPortAnnotationKey] = strconv.Itoa(bm.Port)
	}
	if bm.Path != "" && bm.Path != defaultBookmarkPath {
		labels[BookmarkPathAnnotationKey] = bm.Path
	}
	if bm.Icon != "" {
		labels[BookmarkIconAnnotationKey] = bm.Icon
	}
	return labels
}

// URL builds the bookmark href for fqdn, omitting default ports.
func (b Bookmark) URL(fqdn string) string {
	scheme := b.Scheme
	if scheme == "" {
		scheme = schemeHTTPS
	}
	path := b.Path
	if path == "" {
		path = defaultBookmarkPath
	}
	host := fqdn
	if b.Port != 0 && !isDefaultPort(scheme, b.Port) {
		host = fmt.Sprintf("%s:%d", fqdn, b.Port)
	}
	return scheme + "://" + host + path
}

func isDefaultPort(scheme string, port int) bool {
	return (scheme == schemeHTTPS && port == defaultHTTPSPort) ||
		(scheme == schemeHTTP && port == defaultHTTPPort)
}
