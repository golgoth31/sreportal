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

package webserver

import (
	"regexp"
	"strings"
)

// uiModeAssignment matches a previously injected (or build-baked) UI mode script.
var uiModeAssignment = regexp.MustCompile(`<script>window\.__SREPORTAL_UI__="[^"]*";[^<]*</script>`)

// headClose matches the first </head> tag, case-insensitively.
var headClose = regexp.MustCompile(`(?i)</head>`)

const (
	// UIClassic is the existing Soft Material web UI.
	UIClassic = "classic"
	// UIRestyle is the dark-only, denser visual restyle of the same pages.
	UIRestyle = "restyle"
)

// ParseUIMode maps an environment or config value to a supported UI mode.
// Matching ignores case and surrounding whitespace. Empty and unknown values
// resolve to the classic UI; ok is false only for a non-empty unknown value,
// so callers can report the misconfiguration.
func ParseUIMode(raw string) (mode string, ok bool) {
	switch v := strings.ToLower(strings.TrimSpace(raw)); v {
	case UIRestyle:
		return UIRestyle, true
	case UIClassic, "":
		return UIClassic, true
	default:
		return UIClassic, false
	}
}

// ResolveUIMode maps an environment or config value to a supported UI mode.
// Empty and unknown values keep the classic UI so existing installs stay unchanged.
func ResolveUIMode(raw string) string {
	mode, _ := ParseUIMode(raw)
	return mode
}

// uiModeSnippet returns the inline script that exposes the UI mode to the SPA.
// It also sets data-ui (and the dark class for restyle) on <html> before the
// bundle loads, so the first paint already uses the right skin.
func uiModeSnippet(mode string) []byte {
	js := `window.__SREPORTAL_UI__="` + mode + `";document.documentElement.dataset.ui="` + mode + `";`
	if mode == UIRestyle {
		js += `document.documentElement.classList.add("dark");`
	}
	return []byte("<script>" + js + "</script>")
}

// InjectUIMode writes window.__SREPORTAL_UI__ into an HTML document.
// An existing assignment is replaced so the operator environment stays authoritative.
// The script goes before the first </head> (any case); without one it is prepended and headFound is false,
// so callers can report the malformed document.
func InjectUIMode(html []byte, mode string) (out []byte, headFound bool) {
	snippet := uiModeSnippet(ResolveUIMode(mode))
	html = uiModeAssignment.ReplaceAll(html, nil)
	if loc := headClose.FindIndex(html); loc != nil {
		out = make([]byte, 0, len(html)+len(snippet))
		out = append(out, html[:loc[0]]...)
		out = append(out, snippet...)
		return append(out, html[loc[0]:]...), true
	}
	return append(snippet, html...), false
}
