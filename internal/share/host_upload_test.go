package share

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func postHostUploadFolder(h http.Handler, token, remoteAddr, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/host/upload-folder", bytes.NewBufferString(body))
	req.RemoteAddr = remoteAddr
	if token != "" {
		req.Header.Set("X-LanBeam-Host-Token", token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHostUploadFolderStreamPreservesStructureAndHostIsolation(t *testing.T) {
	root := t.TempDir()
	src := t.TempDir()
	if err := os.MkdirAll(filepath.Join(src, "nested", "deep"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "top.txt"), []byte("top-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "nested", "deep", "leaf.txt"), []byte("leaf-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, root, nil, HostActions{
		PickFolder: func(_ string) (string, error) { return src, nil },
	})
	h := m.Handler()

	payload, _ := json.Marshal(map[string]any{
		"path":   src,
		"target": "stream",
		"sender": "Desktop",
	})

	// Remote LAN access must be rejected by the /api/host/* guard.
	rec := postHostUploadFolder(h, "", "192.168.1.40:51000", string(payload))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote without token = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}
	rec = postHostUploadFolder(h, m.HostToken(), "192.168.1.40:51001", string(payload))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote with token = %d, want 403; body=%s", rec.Code, rec.Body.String())
	}

	// Authorized loopback session uploads the picked folder.
	rec = postHostUploadFolder(h, m.HostToken(), "127.0.0.1:51002", string(payload))
	if rec.Code != http.StatusOK {
		t.Fatalf("host upload-folder = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		RootRelPath string     `json:"rootRelPath"`
		Attachment  Attachment `json:"attachment"`
		Message     *Message   `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !resp.Attachment.IsDir || resp.Attachment.FileCount != 2 || resp.Attachment.Size != int64(len("top-content")+len("leaf-content")) {
		t.Fatalf("folder attachment mismatch: %+v", resp.Attachment)
	}
	if resp.Message == nil || resp.Message.Type != "folder" || resp.Message.Sender != "Desktop" {
		t.Fatalf("expected folder message from Desktop, got %+v", resp.Message)
	}
	if got := readTestFile(t, filepath.Join(m.server.opts.StorageRoot, filepath.FromSlash(resp.RootRelPath), "top.txt")); got != "top-content" {
		t.Fatalf("top.txt = %q", got)
	}
	if got := readTestFile(t, filepath.Join(m.server.opts.StorageRoot, filepath.FromSlash(resp.RootRelPath), "nested", "deep", "leaf.txt")); got != "leaf-content" {
		t.Fatalf("nested/deep/leaf.txt = %q", got)
	}
	msgs := m.server.store.List()
	if len(msgs) != 1 || msgs[0].Type != "folder" || msgs[0].Sender != "Desktop" {
		t.Fatalf("expected one folder message in store, got %+v", msgs)
	}
}

func TestHostUploadFolderGuardsAndDirTarget(t *testing.T) {
	root := t.TempDir()
	src := t.TempDir()
	if err := os.WriteFile(filepath.Join(src, "file.txt"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, root, nil, HostActions{
		PickFolder: func(_ string) (string, error) { return src, nil },
	})
	h := m.Handler()
	token := m.HostToken()

	cases := []struct {
		name   string
		body   map[string]any
		status int
	}{
		{"relative path", map[string]any{"path": "relative/folder", "target": "stream"}, http.StatusBadRequest},
		{"missing path", map[string]any{"path": filepath.Join(src, "nope"), "target": "stream"}, http.StatusBadRequest},
		{"source inside storage root", map[string]any{"path": m.server.opts.StorageRoot, "target": "stream"}, http.StatusBadRequest},
		{"invalid target", map[string]any{"path": src, "target": "elsewhere"}, http.StatusBadRequest},
	}
	for _, tc := range cases {
		payload, _ := json.Marshal(tc.body)
		rec := postHostUploadFolder(h, token, "127.0.0.1:52000", string(payload))
		if rec.Code != tc.status {
			t.Errorf("%s = %d, want %d; body=%s", tc.name, rec.Code, tc.status, rec.Body.String())
		}
	}

	// Directory target writes into shared root without creating a chat message.
	payload, _ := json.Marshal(map[string]any{"path": src, "target": "dir", "sender": "Desktop"})
	rec := postHostUploadFolder(h, token, "127.0.0.1:52001", string(payload))
	if rec.Code != http.StatusOK {
		t.Fatalf("dir target = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		RootRelPath string     `json:"rootRelPath"`
		Attachment  Attachment `json:"attachment"`
		Message     *Message   `json:"message"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode dir response: %v", err)
	}
	if resp.Message != nil || resp.Attachment.IsDir != true {
		t.Fatalf("dir target should not announce a chat message: %+v", resp)
	}
	if got := readTestFile(t, filepath.Join(root, filepath.FromSlash(resp.RootRelPath), "file.txt")); got != "data" {
		t.Fatalf("dir uploaded file.txt = %q", got)
	}

	// Host requests keep working while directory sharing is paused ( LAN clients are blocked).
	if _, _, err := m.UpdateConfig(HostConfigPatch{DirPaused: boolPtr(true)}); err != nil {
		t.Fatal(err)
	}
	rec = postHostUploadFolder(h, token, "127.0.0.1:52002", string(payload))
	if rec.Code != http.StatusOK {
		t.Fatalf("host dir target while paused = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	streamPayload, _ := json.Marshal(map[string]any{"path": src, "target": "stream"})
	rec = postHostUploadFolder(h, token, "127.0.0.1:52003", string(streamPayload))
	if rec.Code != http.StatusOK {
		t.Fatalf("stream while dir paused = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}

	// Read-only mode rejects everything.
	if err := m.server.opts.Normalize(); err != nil {
		t.Fatal(err)
	}
	m.server.opts.ReadOnly = true
	rec = postHostUploadFolder(h, token, "127.0.0.1:52004", string(streamPayload))
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "READ_ONLY") {
		t.Fatalf("read-only = %d %s, want 403 READ_ONLY", rec.Code, rec.Body.String())
	}
}

func readTestFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read %s: %v", p, err)
	}
	return string(b)
}

func boolPtr(v bool) *bool { return &v }
