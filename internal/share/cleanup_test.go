package share

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeInboxTestFile(t *testing.T, path string, size int, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), size), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatalf("chtimes %s: %v", path, err)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func canonicalTestPath(t *testing.T, path string) string {
	t.Helper()
	eval, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatalf("EvalSymlinks(%q): %v", path, err)
	}
	return eval
}

func TestInboxCleanupRetentionAndSizeOrder(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "received")
	now := time.Now()

	old10 := filepath.Join(inbox, "old10.bin")
	old8 := filepath.Join(inbox, "old8.bin")
	old3a := filepath.Join(inbox, "sub", "old3a.bin")
	old3b := filepath.Join(inbox, "old3b.bin")
	fresh := filepath.Join(inbox, "fresh.bin")
	writeInboxTestFile(t, old10, 100, now.Add(-10*24*time.Hour))
	writeInboxTestFile(t, old8, 100, now.Add(-8*24*time.Hour))
	writeInboxTestFile(t, old3a, 100, now.Add(-3*24*time.Hour))
	writeInboxTestFile(t, old3b, 100, now.Add(-3*24*time.Hour+time.Minute))
	writeInboxTestFile(t, fresh, 100, now.Add(-30*time.Second))

	// Retention deletes >7 days; size cap (250 bytes) then deletes the oldest remaining file.
	res, err := runInboxCleanup(root, "received", 250, 7, now, time.Minute, nil)
	if err != nil {
		t.Fatalf("runInboxCleanup: %v", err)
	}
	if exists(old10) || exists(old8) {
		t.Fatal("expected files older than retention days to be deleted")
	}
	if exists(old3a) || !exists(old3b) {
		t.Fatal("expected size cap to delete oldest remaining file (old3a) and keep old3b")
	}
	if !exists(fresh) {
		t.Fatal("expected fresh file within grace period to survive")
	}
	if res.DeletedCount != 3 || res.DeletedBytes != 300 {
		t.Fatalf("deleted count/bytes = %d/%d, want 3/300", res.DeletedCount, res.DeletedBytes)
	}
	if res.FileCount != 2 || res.UsageBytes != 200 {
		t.Fatalf("remaining files/bytes = %d/%d, want 2/200", res.FileCount, res.UsageBytes)
	}
	if exists(filepath.Join(inbox, "sub")) {
		t.Fatal("expected empty subdirectory to be pruned")
	}
}

func TestInboxCleanupScopeOnlyInboxAndSkipsInternalFiles(t *testing.T) {
	storage := t.TempDir()
	shared := t.TempDir()
	inbox := filepath.Join(storage, "received")
	now := time.Now()
	old := now.Add(-30 * 24 * time.Hour)

	inboxOld := filepath.Join(inbox, "old.txt")
	sharedOld := filepath.Join(shared, "keep-shared.txt")
	history := filepath.Join(storage, ".lanbeam", "history.json")
	part := filepath.Join(inbox, resumableFilePrefix+"abc"+resumablePartSuffix)
	meta := filepath.Join(inbox, resumableFilePrefix+"abc"+resumableMetaSuffix)
	writeInboxTestFile(t, inboxOld, 50, old)
	writeInboxTestFile(t, sharedOld, 50, old)
	writeInboxTestFile(t, history, 50, old)
	writeInboxTestFile(t, part, 50, old)
	writeInboxTestFile(t, meta, 50, old)

	if _, err := runInboxCleanup(storage, "received", 1024*1024, 7, now, time.Minute, nil); err != nil {
		t.Fatalf("runInboxCleanup: %v", err)
	}
	if exists(inboxOld) {
		t.Fatal("old inbox file must be deleted")
	}
	for _, keep := range []string{sharedOld, history, part, meta} {
		if !exists(keep) {
			t.Fatalf("file outside cleanup scope must remain: %s", keep)
		}
	}
}

func TestInboxCleanupSkipsActiveAndSymlinks(t *testing.T) {
	root := t.TempDir()
	inbox := filepath.Join(root, "received")
	now := time.Now()
	old := now.Add(-30 * 24 * time.Hour)

	active := filepath.Join(inbox, "active.bin")
	normal := filepath.Join(inbox, "normal.bin")
	outside := filepath.Join(t.TempDir(), "outside.bin")
	writeInboxTestFile(t, active, 50, old)
	writeInboxTestFile(t, normal, 50, old)
	writeInboxTestFile(t, outside, 50, old)
	link := filepath.Join(inbox, "link.bin")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}

	activeCanon := canonicalTestPath(t, active)
	res, err := runInboxCleanup(root, "received", 1024*1024, 7, now, time.Minute, func(p string) bool {
		return p == active || p == activeCanon
	})
	if err != nil {
		t.Fatalf("runInboxCleanup: %v", err)
	}
	if !exists(active) {
		t.Fatal("active upload file must be skipped")
	}
	if exists(normal) {
		t.Fatal("normal old file must be deleted")
	}
	if !exists(outside) {
		t.Fatal("symlink target outside inbox must never be deleted")
	}
	if !exists(link) {
		t.Fatal("symlink inside inbox should be ignored without being followed or deleted")
	}
	if res.DeletedCount != 1 {
		t.Fatalf("deleted count = %d, want 1", res.DeletedCount)
	}
}

func TestInboxCleanupOptionsDefaultsAndValidation(t *testing.T) {
	root := t.TempDir()
	opts := Options{RootDir: root, InboxDir: "received"}
	if err := opts.Normalize(); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if opts.InboxCleanupDisabled || opts.InboxMaxMB != DefaultInboxMaxMB || opts.InboxRetainDays != DefaultInboxRetainDays {
		t.Fatalf("unexpected defaults: disabled=%v maxMB=%d days=%d", opts.InboxCleanupDisabled, opts.InboxMaxMB, opts.InboxRetainDays)
	}
	for _, bad := range []Options{
		{RootDir: root, InboxMaxMB: MinInboxMaxMB - 1},
		{RootDir: root, InboxMaxMB: MaxInboxMaxMB + 1},
		{RootDir: root, InboxRetainDays: -1},
		{RootDir: root, InboxRetainDays: MaxInboxRetainDays + 1},
	} {
		if err := bad.Normalize(); err == nil {
			t.Fatalf("expected validation error for %+v", bad)
		}
	}
}

func TestHostAPIInboxCleanupIsolationAndRun(t *testing.T) {
	root := t.TempDir()
	storage := t.TempDir()
	m := newTestManager(t, root, func(o *Options) {
		o.StorageRoot = storage
		o.InboxDir = "received"
	}, HostActions{})
	m.RunInboxCleanup()
	h := m.Handler()
	token := m.HostToken()

	old := filepath.Join(storage, "received", "old.txt")
	writeInboxTestFile(t, old, 32, time.Now().Add(-30*24*time.Hour))
	sharedOld := filepath.Join(root, "keep.txt")
	writeInboxTestFile(t, sharedOld, 32, time.Now().Add(-30*24*time.Hour))

	// Remote cannot read or trigger cleanup even with a valid host token.
	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/host/inbox-cleanup"},
		{http.MethodPost, "/api/host/inbox-cleanup/run"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.RemoteAddr = "192.168.1.55:54321"
		req.Header.Set("X-LanBeam-Host-Token", token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("remote %s %s = %d, want 403", tc.method, tc.path, rec.Code)
		}
	}

	// Loopback without token is also rejected.
	req := httptest.NewRequest(http.MethodGet, "/api/host/inbox-cleanup", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("loopback no-token status = %d, want 403", rec.Code)
	}

	hostHeaders := func(r *http.Request) {
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("X-LanBeam-Host-Token", token)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/host/inbox-cleanup", nil)
	hostHeaders(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("host status = %d, want 200", rec.Code)
	}
	var snap InboxCleanupSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	if !snap.Enabled || snap.MaxMB != DefaultInboxMaxMB || snap.RetainDays != DefaultInboxRetainDays || snap.UsageBytes != 32 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	// Invalid thresholds must be rejected.
	req = httptest.NewRequest(http.MethodPost, "/api/host/config", strings.NewReader(`{"inboxMaxMB":1}`))
	hostHeaders(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid inboxMaxMB = %d, want 400", rec.Code)
	}

	// Manual cleanup run deletes only old inbox file and reports it.
	req = httptest.NewRequest(http.MethodPost, "/api/host/inbox-cleanup/run", nil)
	hostHeaders(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("host cleanup run = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode run snapshot: %v", err)
	}
	if exists(old) || snap.DeletedCount != 1 || !exists(sharedOld) {
		t.Fatalf("cleanup result wrong: oldExists=%v deleted=%d sharedExists=%v", exists(old), snap.DeletedCount, exists(sharedOld))
	}

	// Disabling policy stops automatic deletion even after an upload completes.
	off := false
	status, _, err := m.UpdateConfig(HostConfigPatch{InboxCleanupEnabled: &off})
	if err != nil {
		t.Fatalf("disable cleanup: %v", err)
	}
	if status.InboxCleanupEnabled {
		t.Fatal("status should report cleanup disabled")
	}
	old2 := filepath.Join(storage, "received", "old2.txt")
	writeInboxTestFile(t, old2, 32, time.Now().Add(-30*24*time.Hour))
	m.scheduleInboxCleanup()
	time.Sleep(450 * time.Millisecond)
	if !exists(old2) {
		t.Fatal("disabled cleanup must not delete files")
	}
}

func TestInboxCleanupTriggeredAfterStreamUpload(t *testing.T) {
	root := t.TempDir()
	storage := t.TempDir()
	m := newTestManager(t, root, func(o *Options) {
		o.StorageRoot = storage
		o.InboxDir = "received"
	}, HostActions{})
	m.RunInboxCleanup()
	h := m.Handler()

	old := filepath.Join(storage, "received", "stale.txt")
	writeInboxTestFile(t, old, 32, time.Now().Add(-30*24*time.Hour))

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	_ = mw.WriteField("target", "stream")
	_ = mw.WriteField("sender", "tester")
	fw, err := mw.CreateFormFile("file", "fresh.txt")
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	_, _ = io.WriteString(fw, "hello inbox")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/upload?target=stream", &body)
	req.RemoteAddr = "192.168.1.55:54321"
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("upload status = %d: %s", rec.Code, rec.Body.String())
	}

	waitUntil(t, 3*time.Second, func() bool { return !exists(old) }, "expected stale inbox file to be auto-cleaned after upload")
	if !exists(filepath.Join(storage, "received", "fresh.txt")) {
		_ = filepath.WalkDir(storage, func(p string, d os.DirEntry, err error) error {
			t.Logf("storage walk: %s", p)
			return nil
		})
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			t.Logf("root walk: %s", p)
			return nil
		})
		t.Fatal("freshly uploaded file must be preserved")
	}
}

func waitUntil(t *testing.T, timeout time.Duration, cond func() bool, msg string) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatal(msg)
}

func TestHostAPIOpenInbox(t *testing.T) {
	root := t.TempDir()
	storage := t.TempDir()
	var opened string
	m := newTestManager(t, root, func(o *Options) {
		o.StorageRoot = storage
		o.InboxDir = "received"
	}, HostActions{
		OpenFolder: func(dir string) error {
			opened = dir
			return nil
		},
	})
	h := m.Handler()
	token := m.HostToken()

	req := httptest.NewRequest(http.MethodPost, "/api/host/open-inbox", nil)
	req.RemoteAddr = "192.168.1.55:54321"
	req.Header.Set("X-LanBeam-Host-Token", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote open-inbox = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/host/open-inbox", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("loopback no-token open-inbox = %d, want 403", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/host/open-inbox", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	req.Header.Set("X-LanBeam-Host-Token", token)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("host open-inbox = %d: %s", rec.Code, rec.Body.String())
	}
	want := canonicalTestPath(t, filepath.Join(storage, "received"))
	if opened != want {
		t.Fatalf("opened = %q, want %q", opened, want)
	}
	if st, err := os.Stat(want); err != nil || !st.IsDir() {
		t.Fatalf("inbox directory should be created on demand: %v", err)
	}
}

func TestHostAPIForceClearInboxIgnoresPolicy(t *testing.T) {
	root := t.TempDir()
	storage := t.TempDir()
	m := newTestManager(t, root, func(o *Options) {
		o.StorageRoot = storage
		o.InboxDir = "received"
	}, HostActions{})
	m.RunInboxCleanup()
	h := m.Handler()
	token := m.HostToken()

	off := false
	capMB, retainDays := 100, 365
	if _, _, err := m.UpdateConfig(HostConfigPatch{
		InboxCleanupEnabled: &off,
		InboxMaxMB:          &capMB,
		InboxRetainDays:     &retainDays,
	}); err != nil {
		t.Fatalf("disable cleanup policy: %v", err)
	}

	inbox := filepath.Join(storage, "received")
	now := time.Now()
	fresh := filepath.Join(inbox, "fresh.bin")
	nested := filepath.Join(inbox, "sub", "recent.bin")
	old := filepath.Join(inbox, "old.bin")
	writeInboxTestFile(t, fresh, 24, now)
	writeInboxTestFile(t, nested, 24, now.Add(-time.Minute))
	writeInboxTestFile(t, old, 24, now.Add(-400*24*time.Hour))
	shared := filepath.Join(root, "keep.txt")
	writeInboxTestFile(t, shared, 24, now.Add(-400*24*time.Hour))
	part := filepath.Join(inbox, ".lanbeam-up-abc"+resumablePartSuffix)
	writeInboxTestFile(t, part, 24, now.Add(-10*time.Minute))
	outsideTarget := filepath.Join(t.TempDir(), "symlink-target.txt")
	writeInboxTestFile(t, outsideTarget, 24, now.Add(-10*time.Minute))
	link := filepath.Join(inbox, "link.txt")
	if err := os.Symlink(outsideTarget, link); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	hostHeaders := func(r *http.Request) {
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("X-LanBeam-Host-Token", token)
	}

	// Remote hosts must never trigger force clear, even with a valid host token.
	req := httptest.NewRequest(http.MethodPost, "/api/host/inbox-cleanup/run", strings.NewReader(`{"force":true}`))
	req.RemoteAddr = "192.168.1.55:54321"
	req.Header.Set("X-LanBeam-Host-Token", token)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote force clear = %d, want 403", rec.Code)
	}
	if !exists(fresh) {
		t.Fatal("remote force clear must not delete inbox files")
	}

	// Malformed JSON is rejected.
	req = httptest.NewRequest(http.MethodPost, "/api/host/inbox-cleanup/run", strings.NewReader(`{`))
	hostHeaders(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid force body = %d, want 400", rec.Code)
	}

	// Non-force run respects the disabled policy.
	req = httptest.NewRequest(http.MethodPost, "/api/host/inbox-cleanup/run", nil)
	hostHeaders(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("policy run = %d: %s", rec.Code, rec.Body.String())
	}
	var snap InboxCleanupSnapshot
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode policy snapshot: %v", err)
	}
	if snap.Enabled || snap.DeletedCount != 0 || !exists(fresh) || !exists(old) {
		t.Fatalf("policy run should be a no-op when disabled: %+v", snap)
	}

	// Force clear ignores the disabled switch, size cap, retention days and mtime grace.
	req = httptest.NewRequest(http.MethodPost, "/api/host/inbox-cleanup/run", strings.NewReader(`{"force":true}`))
	hostHeaders(req)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("force clear = %d: %s", rec.Code, rec.Body.String())
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &snap); err != nil {
		t.Fatalf("decode force snapshot: %v", err)
	}
	if snap.DeletedCount != 3 || snap.DeletedBytes != 72 || snap.UsageBytes != 0 || snap.Enabled {
		t.Fatalf("unexpected force clear snapshot: %+v", snap)
	}
	if exists(fresh) || exists(nested) || exists(old) {
		t.Fatal("force clear must delete all deletable inbox files regardless of age or policy")
	}
	if !exists(shared) || !exists(part) || !exists(outsideTarget) {
		t.Fatal("force clear must preserve shared files, internal upload fragments and symlink targets")
	}
}
