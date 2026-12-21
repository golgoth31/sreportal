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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/golgoth31/sreportal/internal/webserver"
)

func TestSpaHandler_IndexHTML_ServesDocumentWithoutUIModeScript(t *testing.T) {
	indexHTML := "<html><head><title>SRE Portal</title></head><body></body></html>"
	handler := newUIServerWithIndex(t, indexHTML)

	body := getBody(t, handler, "/")

	assert.Equal(t, indexHTML, body)
	assert.NotContains(t, body, "__SREPORTAL_UI__")
	assert.NotContains(t, body, "data-ui")
}

func TestSpaHandler_SPAFallback_ServesIndexWithoutUIModeScript(t *testing.T) {
	indexHTML := "<html><head><title>SRE Portal</title></head><body></body></html>"
	handler := newUIServerWithIndex(t, indexHTML)

	body := getBody(t, handler, "/main/links")

	assert.Equal(t, indexHTML, body)
	assert.NotContains(t, body, "__SREPORTAL_UI__")
}

func TestSpaHandler_StaticAsset_ServesUnchanged(t *testing.T) {
	handler := newUIServer(t)

	body := getBody(t, handler, "/app.js")

	assert.Equal(t, "console.log('app')", body)
	assert.NotContains(t, body, "__SREPORTAL_UI__")
}

func newUIServer(t *testing.T) http.Handler {
	t.Helper()
	return newUIServerWithIndex(t, "<html><head><title>SRE Portal</title></head><body></body></html>")
}

func newUIServerWithIndex(t *testing.T, indexHTML string) http.Handler {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte(indexHTML), 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "app.js"), []byte("console.log('app')"), 0o644))

	return webserver.New(webserver.Config{
		WebRoot: dir,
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

func TestSpaHandler_IndexHTML_SetsNoCache(t *testing.T) {
	handler := newUIServer(t)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"))
}

func TestSpaHandler_RepeatedRequest_ServesSameBody(t *testing.T) {
	handler := newUIServer(t)

	first := getBody(t, handler, "/")
	second := getBody(t, handler, "/")

	assert.Equal(t, first, second)
	assert.NotContains(t, second, "__SREPORTAL_UI__")
}

func TestSpaHandler_IndexChangedOnDisk_ServesFreshBody(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index.html")
	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>v1</title></head></html>"), 0o644))
	handler := webserver.New(webserver.Config{WebRoot: dir}, nil, nil, nil).Handler()

	assert.Contains(t, getBody(t, handler, "/"), "<title>v1</title>")

	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>version2</title></head></html>"), 0o644))
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(indexPath, future, future))

	body := getBody(t, handler, "/")
	assert.Contains(t, body, "<title>version2</title>")
	assert.NotContains(t, body, "__SREPORTAL_UI__")
}
