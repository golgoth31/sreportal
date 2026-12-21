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
	"bytes"
	"regexp"
	"strings"
)

var uiModeAssignment = regexp.MustCompile(`<script>window\.__SREPORTAL_UI__="[^"]*";</script>`)

const (
	// UIClassic is the existing Soft Material web UI.
	UIClassic = "classic"
	// UIRestyle is the Night Watch / Workbench visual restyle of the same pages.
	UIRestyle = "restyle"
)

// ResolveUIMode maps an environment or config value to a supported UI mode.
// Empty and unknown values keep the classic UI so existing installs stay unchanged.
func ResolveUIMode(raw string) string {
	if strings.EqualFold(strings.TrimSpace(raw), UIRestyle) {
		return UIRestyle
	}
	return UIClassic
}

// InjectUIMode writes window.__SREPORTAL_UI__ into an HTML document.
// An existing assignment is replaced so the operator environment stays authoritative.
func InjectUIMode(html []byte, mode string) []byte {
	resolved := ResolveUIMode(mode)
	snippet := []byte(`<script>window.__SREPORTAL_UI__="` + resolved + `";</script>`)
	html = uiModeAssignment.ReplaceAll(html, nil)
	if bytes.Contains(html, []byte("</head>")) {
		return bytes.Replace(html, []byte("</head>"), append(snippet, []byte("</head>")...), 1)
	}
	return append(snippet, html...)
}
