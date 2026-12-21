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

package webserver_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/golgoth31/sreportal/internal/webserver"
)

func TestResolveUIMode_Empty_ReturnsClassic(t *testing.T) {
	assert.Equal(t, "classic", webserver.ResolveUIMode(""))
}

func TestResolveUIMode_Classic_ReturnsClassic(t *testing.T) {
	assert.Equal(t, "classic", webserver.ResolveUIMode("classic"))
}

func TestResolveUIMode_Restyle_ReturnsRestyle(t *testing.T) {
	assert.Equal(t, "restyle", webserver.ResolveUIMode("restyle"))
}

func TestResolveUIMode_Unknown_ReturnsClassic(t *testing.T) {
	assert.Equal(t, "classic", webserver.ResolveUIMode("night-watch"))
}

func TestResolveUIMode_MixedCaseRestyle_ReturnsRestyle(t *testing.T) {
	assert.Equal(t, "restyle", webserver.ResolveUIMode(" Restyle "))
}

func TestInjectUIMode_InsertsWindowValueBeforeHeadClose(t *testing.T) {
	html := []byte("<html><head><title>SRE Portal</title></head><body></body></html>")

	out, _ := webserver.InjectUIMode(html, "restyle")
	got := string(out)

	assert.Contains(t, got, `window.__SREPORTAL_UI__="restyle"`)
	assert.Contains(t, got, "</head>")
	assert.Less(t, indexOf(got, `window.__SREPORTAL_UI__="restyle"`), indexOf(got, "</head>"))
}

func TestInjectUIMode_UnknownMode_InjectsClassic(t *testing.T) {
	html := []byte("<html><head></head><body></body></html>")

	out, _ := webserver.InjectUIMode(html, "unknown")
	got := string(out)

	assert.Contains(t, got, `window.__SREPORTAL_UI__="classic"`)
	assert.NotContains(t, got, `window.__SREPORTAL_UI__="unknown"`)
}

func TestInjectUIMode_ExistingAssignment_ReplacesWithConfiguredMode(t *testing.T) {
	html := []byte(`<html><head><script>window.__SREPORTAL_UI__="classic";</script></head><body></body></html>`)

	out, _ := webserver.InjectUIMode(html, "restyle")
	got := string(out)

	assert.Contains(t, got, `window.__SREPORTAL_UI__="restyle"`)
	assert.NotContains(t, got, `window.__SREPORTAL_UI__="classic"`)
	assert.Equal(t, 1, strings.Count(got, "__SREPORTAL_UI__"))
}

func TestSpaHandler_BakedClassicIndex_RestyleReplacesAssignment(t *testing.T) {
	handler := newUIServerWithIndex(t, "restyle", `<html><head><script>window.__SREPORTAL_UI__="classic";</script></head><body></body></html>`)

	body := getBody(t, handler, "/")

	assert.Contains(t, body, `window.__SREPORTAL_UI__="restyle"`)
	assert.NotContains(t, body, `window.__SREPORTAL_UI__="classic"`)
	assert.Equal(t, 1, strings.Count(body, "__SREPORTAL_UI__"))
}

func TestSpaHandler_IndexHTML_DefaultInjectsClassic(t *testing.T) {
	handler := newUIServer(t, "")

	body := getBody(t, handler, "/")

	assert.Contains(t, body, `window.__SREPORTAL_UI__="classic"`)
}

func TestSpaHandler_IndexHTML_RestyleInjectsRestyle(t *testing.T) {
	handler := newUIServer(t, "restyle")

	body := getBody(t, handler, "/index.html")

	assert.Contains(t, body, `window.__SREPORTAL_UI__="restyle"`)
}

func TestSpaHandler_SPAFallback_InjectsConfiguredMode(t *testing.T) {
	handler := newUIServer(t, "restyle")

	body := getBody(t, handler, "/main/links")

	assert.Contains(t, body, `window.__SREPORTAL_UI__="restyle"`)
}

func TestSpaHandler_StaticAsset_DoesNotInjectUIMode(t *testing.T) {
	handler := newUIServer(t, "restyle")

	body := getBody(t, handler, "/app.js")

	assert.Equal(t, "console.log('app')", body)
	assert.NotContains(t, body, "__SREPORTAL_UI__")
}

func newUIServer(t *testing.T, ui string) http.Handler {
	t.Helper()
	return newUIServerWithIndex(t, ui, "<html><head><title>SRE Portal</title></head><body></body></html>")
}

func newUIServerWithIndex(t *testing.T, ui, indexHTML string) http.Handler {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte(indexHTML), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log('app')"), 0o644))

	return webserver.New(webserver.Config{
		WebRoot: dir,
		UI:      ui,
	}, nil, nil, nil).Handler()
}

func getBody(t *testing.T, handler http.Handler, path string) string {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	body, err := io.ReadAll(rec.Body)
	require.NoError(t, err)
	return string(body)
}

func indexOf(s, substr string) int {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return i
		}
	}
	return -1
}

func TestParseUIMode(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"", webserver.UIClassic, true},
		{webserver.UIClassic, webserver.UIClassic, true},
		{" CLASSIC ", webserver.UIClassic, true},
		{webserver.UIRestyle, webserver.UIRestyle, true},
		{" Restyle ", webserver.UIRestyle, true},
		{"restyel", webserver.UIClassic, false},
		{"dark", webserver.UIClassic, false},
	}
	for _, tc := range cases {
		got, ok := webserver.ParseUIMode(tc.raw)
		assert.Equal(t, tc.want, got, "raw=%q", tc.raw)
		assert.Equal(t, tc.wantOK, ok, "raw=%q", tc.raw)
	}
}

func TestInjectUIMode_NoHeadClose_PrependsAndReportsMissingHead(t *testing.T) {
	out, headFound := webserver.InjectUIMode([]byte("<body></body>"), webserver.UIRestyle)

	assert.False(t, headFound)
	assert.True(t, strings.HasPrefix(string(out), `<script>window.__SREPORTAL_UI__="restyle";`))
}

func TestInjectUIMode_Restyle_SetsDataUIAndDarkBeforeBundle(t *testing.T) {
	out, headFound := webserver.InjectUIMode([]byte("<html><head></head></html>"), webserver.UIRestyle)
	got := string(out)

	assert.True(t, headFound)
	assert.Contains(t, got, `document.documentElement.dataset.ui="restyle";`)
	assert.Contains(t, got, `document.documentElement.classList.add("dark");`)
}

func TestInjectUIMode_Classic_DoesNotForceDark(t *testing.T) {
	out, _ := webserver.InjectUIMode([]byte("<html><head></head></html>"), "classic")
	got := string(out)

	assert.Contains(t, got, `document.documentElement.dataset.ui="classic";`)
	assert.NotContains(t, got, "classList")
}

func TestInjectUIMode_PreviouslyInjected_ReplacesFullScript(t *testing.T) {
	first, _ := webserver.InjectUIMode([]byte("<html><head></head></html>"), webserver.UIRestyle)

	out, _ := webserver.InjectUIMode(first, "classic")
	got := string(out)

	assert.Equal(t, 1, strings.Count(got, "<script>"))
	assert.Contains(t, got, `window.__SREPORTAL_UI__="classic"`)
	assert.NotContains(t, got, "classList")
}

func TestSpaHandler_IndexHTML_SetsNoCache(t *testing.T) {
	handler := newUIServer(t, webserver.UIRestyle)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
}

func TestSpaHandler_RepeatedRequest_ServesSingleInjection(t *testing.T) {
	handler := newUIServer(t, webserver.UIRestyle)

	first := getBody(t, handler, "/")
	second := getBody(t, handler, "/")

	assert.Equal(t, first, second)
	assert.Equal(t, 1, strings.Count(second, "__SREPORTAL_UI__"))
}

func TestSpaHandler_IndexChangedOnDisk_ServesFreshInjectedBody(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index.html")
	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>v1</title></head></html>"), 0o644))
	handler := webserver.New(webserver.Config{WebRoot: dir, UI: webserver.UIRestyle}, nil, nil, nil).Handler()

	assert.Contains(t, getBody(t, handler, "/"), "<title>v1</title>")

	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>version2</title></head></html>"), 0o644))
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(indexPath, future, future))

	body := getBody(t, handler, "/")
	assert.Contains(t, body, "<title>version2</title>")
	assert.Contains(t, body, `window.__SREPORTAL_UI__="restyle"`)
}
