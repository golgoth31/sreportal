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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/golgoth31/sreportal/internal/webserver"
)

func TestSpaHandler_ServesFilesUnchanged(t *testing.T) {
	indexHTML := "<html><head><title>SRE Portal</title></head><body></body></html>"
	handler := newUIServerWithIndex(t, indexHTML)

	tests := map[string]struct {
		path string
		want string
	}{
		"index":        {path: "/", want: indexHTML},
		"SPA fallback": {path: "/main/links", want: indexHTML},
		"static asset": {path: "/app.js", want: "console.log('app')"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, getBody(t, handler, tc.path))
		})
	}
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
