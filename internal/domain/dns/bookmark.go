package dns

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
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
	maxBookmarkIconLen  = 128
)

var bookmarkIconRe = regexp.MustCompile(`^[a-z0-9._-]+$`)

// Bookmark is a sanitized HTTP(S) shortcut for an FQDN.
// Build it only through NewBookmark or ParseBookmark, which enforce the
// invariants: Scheme is http or https, Port is 0 or 1-65535, Path starts
// with / and has no control characters, and Icon is empty or matches
// ^[a-z0-9._-]+$ (at most 128 characters).
type Bookmark struct {
	Scheme string
	Port   int
	Path   string
	Icon   string
}

// ParseBookmark reads bookmark annotations from endpoint labels.
// It returns nil when the FQDN is not opted in, or when the record type is TXT.
// The opt-in value must be exactly "true"; any other value is ignored with a
// warning. Invalid optional values fall back to defaults and produce warnings.
// Callers are responsible for logging the warnings.
func ParseBookmark(labels map[string]string, fqdn, recordType string) (*Bookmark, []string) {
	optIn, present := labels[BookmarkAnnotationKey]
	if !present {
		return nil, nil
	}
	if optIn != bookmarkValueTrue {
		return nil, []string{fmt.Sprintf("bookmark annotation value %q on %s ignored, expected \"true\"", optIn, fqdn)}
	}
	if recordType == "TXT" {
		return nil, []string{fmt.Sprintf("bookmark annotation on TXT record %s ignored", fqdn)}
	}

	var warnings []string
	port := 0
	if raw := strings.TrimSpace(labels[BookmarkPortAnnotationKey]); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("invalid bookmark port %q on %s", raw, fqdn))
		} else {
			port = p
		}
	}

	bm, more := NewBookmark(
		labels[BookmarkSchemeAnnotationKey],
		port,
		labels[BookmarkPathAnnotationKey],
		labels[BookmarkIconAnnotationKey],
		fqdn,
	)
	return bm, append(warnings, more...)
}

// NewBookmark builds a sanitized bookmark from typed values.
// Empty values take defaults; invalid values fall back to defaults and produce warnings.
func NewBookmark(scheme string, port int, path, icon, fqdn string) (*Bookmark, []string) {
	bm := &Bookmark{
		Scheme: schemeHTTPS,
		Path:   defaultBookmarkPath,
	}
	var warnings []string
	warn := func(field string, raw any) {
		warnings = append(warnings, fmt.Sprintf("invalid bookmark %s %q on %s", field, fmt.Sprint(raw), fqdn))
	}

	if raw := strings.TrimSpace(scheme); raw != "" {
		if s := strings.ToLower(raw); s == schemeHTTP || s == schemeHTTPS {
			bm.Scheme = s
		} else {
			warn("scheme", raw)
		}
	}

	if port != 0 {
		if port >= 1 && port <= 65535 {
			bm.Port = port
		} else {
			warn("port", port)
		}
	}

	if raw := strings.TrimSpace(path); raw != "" {
		if strings.HasPrefix(raw, "/") && !strings.ContainsFunc(raw, unicode.IsControl) {
			bm.Path = raw
		} else {
			warn("path", raw)
		}
	}

	if raw := strings.TrimSpace(icon); raw != "" {
		if i := strings.ToLower(raw); len(i) <= maxBookmarkIconLen && bookmarkIconRe.MatchString(i) {
			bm.Icon = i
		} else {
			warn("icon", raw)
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

// URL builds the bookmark href for fqdn. A port equal to the scheme default
// (443 for https, 80 for http) is omitted.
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
