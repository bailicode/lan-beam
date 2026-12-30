package share

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStreamFolderBrowseWithNoDirShareAndPathGuards(t *testing.T) {
	personal := t.TempDir()
	storage := t.TempDir()
	src := filepath.Join(t.TempDir(), "sample")
	if err := os.MkdirAll(filepath.Join(src, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "readme.txt"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "sub", "nested.txt"), []byte("nested"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(storage, ".lanbeam"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storage, ".lanbeam", "history.json"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}

	var opened []string
	m := newTestManager(t, personal, func(o *Options) {
		o.StorageRoot = storage
		o.NoDirShare = true
		o.InboxDir = "received"
	}, HostActions{OpenFolder: func(dir string) error {
		opened = append(opened, dir)
		return nil
	}})
	h := m.Handler()
	doHost := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:54321"
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
	doRemote := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.RemoteAddr = "192.168.1.55:54321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	body, _ := json.Marshal(map[string]any{"path": src, "target": "stream", "sender": "repro"})
	up := doHost(http.MethodPost, "/api/host/upload-folder", string(body))
	if up.Code != http.StatusOK {
		t.Fatalf("upload folder = %d body=%s", up.Code, up.Body.String())
	}
	var upResp struct {
		Attachment Attachment `json:"attachment"`
	}
	if err := json.Unmarshal(up.Body.Bytes(), &upResp); err != nil {
		t.Fatal(err)
	}
	root := upResp.Attachment.RelPath
	if root != "received/sample" {
		t.Fatalf("attachment relPath = %q, want received/sample", root)
	}

	if rec := doRemote(http.MethodGet, "/api/files", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote /api/files = %d, want 503 with NoDirShare", rec.Code)
	}

	listURL := func(p, r string) string {
		return "/api/stream/files?path=" + p + "&root=" + r
	}
	browse := doRemote(http.MethodGet, listURL(root, root), "")
	if browse.Code != http.StatusOK {
		t.Fatalf("remote stream folder browse = %d body=%s, want 200", browse.Code, browse.Body.String())
	}
	var data struct {
		Entries     []fileEntry  `json:"entries"`
		Breadcrumbs []breadcrumb `json:"breadcrumbs"`
	}
	if err := json.Unmarshal(browse.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Entries) != 2 || !data.Entries[0].IsDir || data.Entries[0].Name != "sub" || data.Entries[1].Name != "readme.txt" {
		t.Fatalf("unexpected stream entries: %+v", data.Entries)
	}
	if len(data.Breadcrumbs) != 1 || data.Breadcrumbs[0].Name != "sample" || data.Breadcrumbs[0].Path != root {
		t.Fatalf("unexpected stream breadcrumbs: %+v", data.Breadcrumbs)
	}

	sub := doRemote(http.MethodGet, listURL(root+"/sub", root), "")
	if sub.Code != http.StatusOK {
		t.Fatalf("remote subfolder browse = %d body=%s", sub.Code, sub.Body.String())
	}
	var subData struct {
		Entries     []fileEntry  `json:"entries"`
		Breadcrumbs []breadcrumb `json:"breadcrumbs"`
	}
	if err := json.Unmarshal(sub.Body.Bytes(), &subData); err != nil {
		t.Fatal(err)
	}
	if len(subData.Entries) != 1 || subData.Entries[0].Name != "nested.txt" || len(subData.Breadcrumbs) != 2 {
		t.Fatalf("unexpected subfolder browse result: %+v", subData)
	}
	if subData.Entries[0].RelPath != root+"/sub/nested.txt" {
		t.Fatalf("nested entry relPath = %q, want %s", subData.Entries[0].RelPath, root+"/sub/nested.txt")
	}

	for _, bad := range []string{
		listURL(".lanbeam", ".lanbeam"),
		listURL("received", "received"),
		listURL("received/other", root),
		listURL("", ""),
	} {
		if rec := doRemote(http.MethodGet, bad, ""); rec.Code != http.StatusForbidden {
			t.Errorf("GET %s = %d body=%s, want 403", bad, rec.Code, rec.Body.String())
		}
	}
	if rec := doRemote(http.MethodGet, listURL(root+"/../../.lanbeam", root), ""); rec.Code != http.StatusBadRequest && rec.Code != http.StatusForbidden {
		t.Errorf("traversal attempt = %d body=%s, want 400/403", rec.Code, rec.Body.String())
	}

	openBody, _ := json.Marshal(map[string]string{"path": root})
	if rec := doHost(http.MethodPost, "/api/host/open-folder", string(openBody)); rec.Code != http.StatusOK {
		t.Fatalf("host open-folder(stream path) = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	wantAbs := canonicalTestPath(t, filepath.Join(storage, "received", "sample"))
	if len(opened) != 1 || opened[0] != wantAbs {
		t.Fatalf("opened folders = %v, want [%s]", opened, wantAbs)
	}
	badOpen, _ := json.Marshal(map[string]string{"path": ".lanbeam"})
	if rec := doHost(http.MethodPost, "/api/host/open-folder", string(badOpen)); rec.Code != http.StatusForbidden {
		t.Fatalf("host open-folder(unauthorized path) = %d, want 403", rec.Code)
	}
}

func TestEmbeddedWebUIStreamFolderBrowseGuardrails(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatal(err)
	}
	html, appJS, css := string(htmlBytes), string(appBytes), string(cssBytes)
	for _, needle := range []string{
		`id="folder-browser-modal"`,
		`id="folder-browser-list"`,
		`id="folder-browser-open-btn"`,
	} {
		if !strings.Contains(html, needle) {
			t.Errorf("index.html missing %q", needle)
		}
	}
	for _, needle := range []string{
		`onClick: () => openFolderBrowser(att.relPath, att.name),`,
		`async function openFolderBrowser(rootRel, rootName)`,
		`/api/stream/files?path=${encodeURIComponent(relPath)}&root=${encodeURIComponent(state.browseRoot)}`,
		`apiFetch('/api/host/open-folder'`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("app.js missing folder browse guardrail %q", needle)
		}
	}
	if strings.Contains(appJS, `loadFiles(att.relPath)`) {
		t.Error("app.js folder attachment browse must not call loadFiles (shared directory explorer)")
	}
	if !strings.Contains(css, ".folder-browser-row {") {
		t.Error("style.css missing .folder-browser-row layout")
	}

	i18nBytes, err := webFS.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	i18nJS := string(i18nBytes)
	for _, key := range []string{"folderBrowser.title", "folderBrowser.openHost", "folderBrowser.empty"} {
		if n := strings.Count(i18nJS, "'"+key+"':"); n != 3 {
			t.Errorf("i18n.js key %q appears %d times, want 3 (zh-CN/ja/en)", key, n)
		}
	}
}
