package share

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoDirShareBlocksDirectoryButKeepsStreamInPrivateStorage verifies that with
// directory sharing off, remote clients cannot browse personal folders while
// live stream uploads/downloads still work against the private storage root.
func TestNoDirShareBlocksDirectoryButKeepsStreamInPrivateStorage(t *testing.T) {
	personal := t.TempDir()
	storage := t.TempDir()
	if err := os.WriteFile(filepath.Join(personal, "secret.txt"), []byte("do-not-share"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, personal, func(o *Options) {
		o.StorageRoot = storage
		o.NoDirShare = true
		o.InboxDir = "received"
	}, HostActions{})
	h := m.Handler()

	doRemote := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, target, strings.NewReader(body))
		req.RemoteAddr = "192.168.1.55:54321"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	if rec := doRemote(http.MethodGet, "/api/files", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote /api/files = %d, want 503", rec.Code)
	}
	if rec := doRemote(http.MethodGet, "/api/download?path=secret.txt", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote /api/download personal file = %d, want 503", rec.Code)
	}
	if rec := doRemote(http.MethodPut, "/api/upload/raw?name=chat.txt&announce=1", "hello-chat"); rec.Code != http.StatusOK {
		t.Fatalf("stream upload = %d body=%s, want 200", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(storage, "received", "chat.txt")); err != nil {
		t.Fatalf("stream upload did not land in private storage root: %v", err)
	}
	if _, err := os.Stat(filepath.Join(personal, "received", "chat.txt")); !os.IsNotExist(err) {
		t.Fatal("stream upload leaked into personal directory")
	}
	rec := doRemote(http.MethodGet, "/api/download?path=received/chat.txt", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "hello-chat" {
		t.Fatalf("stream attachment download = %d body=%q, want 200 hello-chat", rec.Code, rec.Body.String())
	}
}

// TestManagerDirShareOptInLifecycle verifies that directory sharing stays off
// until explicitly opted in, and that disabling it again keeps stream files live.
func TestManagerDirShareOptInLifecycle(t *testing.T) {
	personal := t.TempDir()
	storage := t.TempDir()
	picked := t.TempDir()
	if err := os.WriteFile(filepath.Join(personal, "secret.txt"), []byte("private"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(picked, "shared.txt"), []byte("shared-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, personal, func(o *Options) {
		o.StorageRoot = storage
		o.NoDirShare = true
		o.InboxDir = "received"
		o.Persist = true
	}, HostActions{})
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

	// Default state: no directory shared, private path hidden from host UI.
	infoRec := doHost(http.MethodGet, "/api/info", "")
	var info map[string]any
	if err := json.Unmarshal(infoRec.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info["noDirShare"] != true || info["dirPaused"] != true {
		t.Fatalf("default info noDirShare=%v dirPaused=%v, want true/true", info["noDirShare"], info["dirPaused"])
	}
	if _, ok := info["rootDir"]; ok {
		t.Fatal("host /api/info leaked private rootDir while noDirShare=true")
	}
	st := m.Status()
	if !st.NoDirShare || st.RootDir != "" {
		t.Fatalf("default status NoDirShare=%v RootDir=%q, want true and empty", st.NoDirShare, st.RootDir)
	}

	// Explicitly pick a folder to enable directory sharing.
	patch, _ := json.Marshal(map[string]any{"rootDir": picked, "noDirShare": false, "dirPaused": false})
	cfgRec := doHost(http.MethodPost, "/api/host/config", string(patch))
	if cfgRec.Code != http.StatusOK {
		t.Fatalf("enable dir share = %d body=%s", cfgRec.Code, cfgRec.Body.String())
	}
	if rec := doRemote(http.MethodGet, "/api/files", ""); rec.Code != http.StatusOK {
		t.Fatalf("remote /api/files after opt-in = %d, want 200", rec.Code)
	}
	if rec := doRemote(http.MethodGet, "/api/download?path=shared.txt", ""); rec.Code != http.StatusOK || rec.Body.String() != "shared-content" {
		t.Fatalf("remote shared.txt = %d body=%q, want 200 shared-content", rec.Code, rec.Body.String())
	}

	// Stream upload while directory is shared still uses private storage root.
	if rec := doRemote(http.MethodPut, "/api/upload/raw?name=chat2.txt&announce=1", "hello-again"); rec.Code != http.StatusOK {
		t.Fatalf("stream upload while sharing = %d body=%s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(storage, "received", "chat2.txt")); err != nil {
		t.Fatalf("stream upload missing in private storage: %v", err)
	}

	// Stop sharing again: personal/picked files blocked, stream attachment stays accessible.
	offPatch, _ := json.Marshal(map[string]any{"noDirShare": true})
	if rec := doHost(http.MethodPost, "/api/host/config", string(offPatch)); rec.Code != http.StatusOK {
		t.Fatalf("disable dir share = %d body=%s", rec.Code, rec.Body.String())
	}
	if rec := doRemote(http.MethodGet, "/api/files", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote /api/files after opt-out = %d, want 503", rec.Code)
	}
	if rec := doRemote(http.MethodGet, "/api/download?path=shared.txt", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote shared.txt after opt-out = %d, want 503", rec.Code)
	}
	rec := doRemote(http.MethodGet, "/api/download?path=received/chat2.txt", "")
	if rec.Code != http.StatusOK || rec.Body.String() != "hello-again" {
		t.Fatalf("stream attachment after opt-out = %d body=%q, want 200 hello-again", rec.Code, rec.Body.String())
	}
	body, _ := io.ReadAll(rec.Body)
	if string(body) != "hello-again" {
		t.Fatalf("attachment body = %q", body)
	}
}

// TestEnablingDirSharePreservesChatHistory verifies that turning on directory
// sharing (or any other host config change) never wipes the live chat stream,
// even when history persistence is off. Only an explicit user clear may erase it.
func TestEnablingDirSharePreservesChatHistory(t *testing.T) {
	personal := t.TempDir()
	storage := t.TempDir()
	picked := t.TempDir()
	if err := os.WriteFile(filepath.Join(picked, "shared.txt"), []byte("shared-content"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, personal, func(o *Options) {
		o.StorageRoot = storage
		o.NoDirShare = true
		o.InboxDir = "received"
		o.Persist = false
	}, HostActions{
		PickFolder: func(_ string) (string, error) { return picked, nil },
	})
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
	listMessages := func() []Message {
		t.Helper()
		rec := doRemote(http.MethodGet, "/api/messages", "")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/messages = %d body=%s", rec.Code, rec.Body.String())
		}
		var payload struct {
			Messages []Message `json:"messages"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
			t.Fatal(err)
		}
		return payload.Messages
	}
	assertMessages := func(phase string, wantTexts []string) []Message {
		t.Helper()
		got := listMessages()
		if len(got) != len(wantTexts) {
			t.Fatalf("%s: got %d messages, want %d (%+v)", phase, len(got), len(wantTexts), got)
		}
		for i, want := range wantTexts {
			if got[i].Text != want {
				t.Fatalf("%s: message[%d].Text = %q, want %q", phase, i, got[i].Text, want)
			}
		}
		return got
	}

	// Chat before directory sharing is enabled (default desktop state: no dir share, no persist).
	for _, text := range []string{"hello-before-share", "second-chat"} {
		if rec := doRemote(http.MethodPost, "/api/messages", text); rec.Code != http.StatusCreated {
			t.Fatalf("POST /api/messages = %d body=%s", rec.Code, rec.Body.String())
		}
	}
	if rec := doRemote(http.MethodPut, "/api/upload/raw?name=chat.txt&announce=1", "chat-attachment"); rec.Code != http.StatusOK {
		t.Fatalf("stream attachment upload = %d body=%s", rec.Code, rec.Body.String())
	}
	before := assertMessages("before enabling dir share", []string{"hello-before-share", "second-chat", ""})
	if len(before[2].Attachments) != 1 || before[2].Attachments[0].RelPath != "received/chat.txt" {
		t.Fatalf("attachment metadata lost before share: %+v", before[2].Attachments)
	}

	// Enable directory sharing via the native folder picker (the real UI path).
	pickBody, _ := json.Marshal(map[string]any{"apply": true})
	if rec := doHost(http.MethodPost, "/api/host/pick-folder", string(pickBody)); rec.Code != http.StatusOK {
		t.Fatalf("POST /api/host/pick-folder = %d body=%s", rec.Code, rec.Body.String())
	}
	after := assertMessages("after enabling dir share", []string{"hello-before-share", "second-chat", ""})
	for i := range before {
		if after[i].ID != before[i].ID {
			t.Fatalf("message[%d] ID changed across config update: %q -> %q", i, before[i].ID, after[i].ID)
		}
	}
	if len(after[2].Attachments) != 1 {
		t.Fatalf("attachment metadata lost after enabling dir share: %+v", after[2].Attachments)
	}
	if rec := doRemote(http.MethodGet, "/api/download?path=received/chat.txt", ""); rec.Code != http.StatusOK || rec.Body.String() != "chat-attachment" {
		t.Fatalf("stream attachment after enabling dir share = %d body=%q", rec.Code, rec.Body.String())
	}
	if rec := doRemote(http.MethodGet, "/api/download?path=shared.txt", ""); rec.Code != http.StatusOK || rec.Body.String() != "shared-content" {
		t.Fatalf("shared directory file after opt-in = %d body=%q", rec.Code, rec.Body.String())
	}

	// Another config change (and turning sharing back off) must also keep the chat intact.
	offPatch, _ := json.Marshal(map[string]any{"noDirShare": true})
	if rec := doHost(http.MethodPost, "/api/host/config", string(offPatch)); rec.Code != http.StatusOK {
		t.Fatalf("disable dir share = %d body=%s", rec.Code, rec.Body.String())
	}
	titlePatch, _ := json.Marshal(map[string]any{"title": "Renamed"})
	if rec := doHost(http.MethodPost, "/api/host/config", string(titlePatch)); rec.Code != http.StatusOK {
		t.Fatalf("change title = %d body=%s", rec.Code, rec.Body.String())
	}
	assertMessages("after disabling dir share and renaming", []string{"hello-before-share", "second-chat", ""})

	// Explicit user clear must still work.
	if rec := doRemote(http.MethodDelete, "/api/messages", ""); rec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/messages = %d body=%s", rec.Code, rec.Body.String())
	}
	if got := listMessages(); len(got) != 0 {
		t.Fatalf("explicit clear left %d messages", len(got))
	}
}

// TestEmbeddedUIDefaultNoDirShareGuardrails locks the default two-pane UI
// (live stream + QR) into the embedded assets so regressions are caught by go test.
func TestEmbeddedUIDefaultNoDirShareGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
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
	indexHTML, appJS, css := string(indexBytes), string(appBytes), string(cssBytes)
	for _, needle := range []string{
		`id="pane-files" class="pane hidden"`,
		`id="tab-files" class="mobile-tab hidden"`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Fatalf("index.html lost default-hidden directory pane/tab: %q", needle)
		}
	}
	for _, needle := range []string{
		`'dir-share-off'`,
		`$('pane-files').classList.toggle('hidden', !shareVisible)`,
		`$('tab-files').classList.toggle('hidden', !shareVisible)`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Fatalf("app.js lost directory visibility sync: %q", needle)
		}
	}
	if !strings.Contains(css, ".workspace.host-mode.dir-share-off") {
		t.Fatal("style.css lost two-pane host layout for no directory share")
	}
}
