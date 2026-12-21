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
	"errors"
	"io"
	"io/fs"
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

const indexHTML = "index.html"

// faultyFS serves index.html and lets each test make Open, Stat or Read fail.
type faultyFS struct {
	openErr map[string]error // keyed by fs path (no leading slash)
	statErr error
	readErr error
}

func (f faultyFS) Open(name string) (fs.File, error) {
	if err, ok := f.openErr[name]; ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	if name != indexHTML {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	return &faultyFile{statErr: f.statErr, readErr: f.readErr}, nil
}

type faultyFile struct {
	statErr error
	readErr error
	done    bool
}

func (f *faultyFile) Stat() (fs.FileInfo, error) {
	if f.statErr != nil {
		return nil, f.statErr
	}
	return fakeInfo{}, nil
}

func (f *faultyFile) Read(p []byte) (int, error) {
	if f.readErr != nil {
		return 0, f.readErr
	}
	if f.done {
		return 0, io.EOF
	}
	f.done = true
	return copy(p, "<html><head></head></html>"), nil
}

func (f *faultyFile) Close() error { return nil }

type fakeInfo struct{}

func (fakeInfo) Name() string       { return indexHTML }
func (fakeInfo) Size() int64        { return 26 }
func (fakeInfo) Mode() fs.FileMode  { return 0o444 }
func (fakeInfo) ModTime() time.Time { return time.Time{} }
func (fakeInfo) IsDir() bool        { return false }
func (fakeInfo) Sys() any           { return nil }

func serveStatus(t *testing.T, fsys fs.FS, path string) int {
	t.Helper()
	handler := webserver.New(webserver.Config{WebFS: fsys, UI: webserver.UIRestyle}, nil, nil, nil).Handler()
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec.Code
}

func TestSpaHandler_IndexReadError_Returns500(t *testing.T) {
	assert.Equal(t, http.StatusInternalServerError, serveStatus(t, faultyFS{readErr: errors.New("io")}, "/"))
}

func TestSpaHandler_IndexStatError_Returns500(t *testing.T) {
	assert.Equal(t, http.StatusInternalServerError, serveStatus(t, faultyFS{statErr: errors.New("io")}, "/index.html"))
}

func TestSpaHandler_AssetPermissionError_Returns500NotIndex(t *testing.T) {
	fsys := faultyFS{openErr: map[string]error{"app.js": fs.ErrPermission}}

	assert.Equal(t, http.StatusInternalServerError, serveStatus(t, fsys, "/app.js"))
}

func TestSpaHandler_MissingIndex_Returns404(t *testing.T) {
	fsys := faultyFS{openErr: map[string]error{indexHTML: fs.ErrNotExist}}

	assert.Equal(t, http.StatusNotFound, serveStatus(t, fsys, "/main/links"))
}

func TestSpaHandler_PathThroughFile_FallsBackToIndex(t *testing.T) {
	handler := newUIServer(t, webserver.UIRestyle)

	body := getBody(t, handler, "/app.js/extra")

	assert.Contains(t, body, `window.__SREPORTAL_UI__="restyle"`)
}

func TestSpaHandler_IndexWithoutHead_PrependsScript(t *testing.T) {
	handler := newUIServerWithIndex(t, webserver.UIRestyle, "<body>no head</body>")

	body := getBody(t, handler, "/")

	assert.True(t, strings.HasPrefix(body, `<script>window.__SREPORTAL_UI__="restyle";`))
	assert.Contains(t, body, "<body>no head</body>")
}

func TestSpaHandler_UppercaseHead_InjectsBeforeIt(t *testing.T) {
	handler := newUIServerWithIndex(t, webserver.UIRestyle, "<HTML><HEAD><TITLE>x</TITLE></HEAD></HTML>")

	body := getBody(t, handler, "/")

	assert.Less(t, strings.Index(body, "__SREPORTAL_UI__"), strings.Index(body, "</HEAD>"))
	assert.True(t, strings.HasPrefix(body, "<HTML>"))
}

func TestSpaHandler_IndexRoutes_SetNoCacheAndETag(t *testing.T) {
	handler := newUIServer(t, webserver.UIRestyle)

	for _, path := range []string{"/", "/index.html", "/main/links"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))

		require.Equal(t, http.StatusOK, rec.Code, path)
		assert.Equal(t, "no-cache", rec.Header().Get("Cache-Control"), path)
		assert.NotEmpty(t, rec.Header().Get("ETag"), path)
		assert.Empty(t, rec.Header().Get("Last-Modified"), path)
	}
}

func TestSpaHandler_MatchingETag_Returns304(t *testing.T) {
	handler := newUIServer(t, webserver.UIRestyle)
	first := httptest.NewRecorder()
	handler.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/", nil))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", first.Header().Get("ETag"))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotModified, rec.Code)
}

func TestSpaHandler_ModeChange_ETagNoLongerMatches(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html><head></head></html>"), 0o644))
	classic := webserver.New(webserver.Config{WebRoot: dir, UI: webserver.UIClassic}, nil, nil, nil).Handler()
	restyle := webserver.New(webserver.Config{WebRoot: dir, UI: webserver.UIRestyle}, nil, nil, nil).Handler()

	first := httptest.NewRecorder()
	classic.ServeHTTP(first, httptest.NewRequest(http.MethodGet, "/", nil))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("If-None-Match", first.Header().Get("ETag"))
	req.Header.Set("If-Modified-Since", time.Now().Add(time.Hour).UTC().Format(http.TimeFormat))
	rec := httptest.NewRecorder()
	restyle.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `window.__SREPORTAL_UI__="restyle"`)
}

func TestSpaHandler_CacheKey_ModTimeOnlyChangeRefreshes(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index.html")
	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>aa</title></head></html>"), 0o644))
	handler := webserver.New(webserver.Config{WebRoot: dir, UI: webserver.UIRestyle}, nil, nil, nil).Handler()
	require.Contains(t, getBody(t, handler, "/"), "<title>aa</title>")

	// Same size, new content and modTime.
	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>bb</title></head></html>"), 0o644))
	future := time.Now().Add(time.Hour)
	require.NoError(t, os.Chtimes(indexPath, future, future))

	assert.Contains(t, getBody(t, handler, "/"), "<title>bb</title>")
}

func TestSpaHandler_CacheKey_SizeOnlyChangeRefreshes(t *testing.T) {
	dir := t.TempDir()
	indexPath := filepath.Join(dir, "index.html")
	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>a</title></head></html>"), 0o644))
	fixed := time.Now().Add(-time.Hour).Truncate(time.Second)
	require.NoError(t, os.Chtimes(indexPath, fixed, fixed))
	handler := webserver.New(webserver.Config{WebRoot: dir, UI: webserver.UIRestyle}, nil, nil, nil).Handler()
	require.Contains(t, getBody(t, handler, "/"), "<title>a</title>")

	// New size, same modTime.
	require.NoError(t, os.WriteFile(indexPath, []byte("<html><head><title>longer</title></head></html>"), 0o644))
	require.NoError(t, os.Chtimes(indexPath, fixed, fixed))

	assert.Contains(t, getBody(t, handler, "/"), "<title>longer</title>")
}
