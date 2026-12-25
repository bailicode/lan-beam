package share

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func doJSONReq(t *testing.T, ts *httptest.Server, method, path string, body any) (*http.Response, map[string]any) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal json: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ts.URL+path, reader)
	if err != nil {
		t.Fatalf("new req: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("do req %s %s: %v", method, path, err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func putChunkReq(t *testing.T, ts *httptest.Server, uploadID string, offset int64, data []byte) (*http.Response, map[string]any) {
	t.Helper()
	u := fmt.Sprintf("%s/api/upload/resumable/%s?offset=%d", ts.URL, uploadID, offset)
	req, err := http.NewRequest(http.MethodPut, u, bytes.NewReader(data))
	if err != nil {
		t.Fatalf("new chunk req: %v", err)
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	resp, err := ts.Client().Do(req)
	if err != nil {
		t.Fatalf("put chunk: %v", err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	var out map[string]any
	_ = json.Unmarshal(raw, &out)
	return resp, out
}

func TestResumableUploadChunkedResumeIdempotentAndComplete(t *testing.T) {
	root := t.TempDir()
	srv, err := NewServer(Options{RootDir: root, InboxDir: "received"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	payload := make([]byte, 1024*1024+137) // >1MB non-aligned
	if _, err := rand.Read(payload); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	chunkSize := 300 * 1024

	// 1. Init session
	resp, initData := doJSONReq(t, ts, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName":    "big-video.bin",
		"size":        len(payload),
		"chunkSize":   chunkSize,
		"fingerprint": "fp-test-123",
		"target":      "stream",
		"sender":      "Phone",
		"announce":    true,
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("init status=%d data=%v", resp.StatusCode, initData)
	}
	if resumed, _ := initData["resumed"].(bool); resumed {
		t.Fatalf("expected resumed=false on first init")
	}
	uploadID, _ := initData["uploadId"].(string)
	if uploadID == "" {
		t.Fatalf("missing uploadId")
	}

	// 2. Upload out-of-order chunk [chunkSize, 2*chunkSize) first
	resp, chunkData := putChunkReq(t, ts, uploadID, int64(chunkSize), payload[chunkSize:2*chunkSize])
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("chunk2 status=%d data=%v", resp.StatusCode, chunkData)
	}
	if contig := int64(chunkData["contiguousOffset"].(float64)); contig != 0 {
		t.Fatalf("expected contiguousOffset=0 when chunk0 missing, got %d", contig)
	}

	// 3. Re-init with same fingerprint should resume same session
	resp, reinit := doJSONReq(t, ts, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName":    "big-video.bin",
		"size":        len(payload),
		"chunkSize":   chunkSize,
		"fingerprint": "fp-test-123",
		"target":      "stream",
		"sender":      "Phone",
		"announce":    true,
	})
	if resp.StatusCode != http.StatusOK || reinit["resumed"] != true || reinit["uploadId"] != uploadID {
		t.Fatalf("expected resume same session, got status=%d data=%v", resp.StatusCode, reinit)
	}

	// 4. Temp files must be hidden from /api/files and blocked from direct download/preview/delete
	resp, filesResp := doJSONReq(t, ts, http.MethodGet, "/api/files?path=received", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("list received status=%d", resp.StatusCode)
	}
	if entries, ok := filesResp["entries"].([]any); ok && len(entries) != 0 {
		t.Fatalf("expected temp upload files hidden in listing, got %v", entries)
	}
	partRel := "received/" + resumableFilePrefix + uploadID + resumablePartSuffix
	dlResp, _ := doJSONReq(t, ts, http.MethodGet, "/api/download?path="+url.QueryEscape(partRel), nil)
	if dlResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 downloading temp part, got %d", dlResp.StatusCode)
	}
	prevResp, _ := doJSONReq(t, ts, http.MethodGet, "/api/preview?path="+url.QueryEscape(partRel), nil)
	if prevResp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 previewing temp part, got %d", prevResp.StatusCode)
	}

	// 5. Complete while missing chunks must return 409
	resp, compErr := doJSONReq(t, ts, http.MethodPost, "/api/upload/resumable/"+uploadID+"/complete", nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 for incomplete complete, got %d data=%v", resp.StatusCode, compErr)
	}

	// 6. Upload overlapping/idempotent chunk + chunk 0 + tail
	if r, d := putChunkReq(t, ts, uploadID, 0, payload[0:chunkSize]); r.StatusCode != http.StatusOK {
		t.Fatalf("chunk0 failed: %d %v", r.StatusCode, d)
	}
	// Duplicate overlap chunk
	if r, d := putChunkReq(t, ts, uploadID, int64(chunkSize/2), payload[chunkSize/2:chunkSize+4096]); r.StatusCode != http.StatusOK {
		t.Fatalf("overlap chunk failed: %d %v", r.StatusCode, d)
	}
	// Oversized chunk beyond declared file size must be rejected
	if r, _ := putChunkReq(t, ts, uploadID, int64(len(payload)-10), make([]byte, 50)); r.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for oversized chunk, got %d", r.StatusCode)
	}
	// Tail chunk
	if r, d := putChunkReq(t, ts, uploadID, int64(2*chunkSize), payload[2*chunkSize:]); r.StatusCode != http.StatusOK {
		t.Fatalf("tail chunk failed: %d %v", r.StatusCode, d)
	}

	// 7. Complete successfully
	resp, compData := doJSONReq(t, ts, http.MethodPost, "/api/upload/resumable/"+uploadID+"/complete", nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("complete failed: status=%d data=%v", resp.StatusCode, compData)
	}
	att := compData["attachment"].(map[string]any)
	relPath := att["relPath"].(string)
	gotBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(relPath)))
	if err != nil {
		t.Fatalf("read final file: %v", err)
	}
	if !bytes.Equal(gotBytes, payload) {
		t.Fatalf("uploaded bytes mismatch (got %d want %d)", len(gotBytes), len(payload))
	}
	if compData["message"] == nil {
		t.Fatalf("expected announced stream message")
	}
	// Meta and part files must be gone
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(partRel))); !os.IsNotExist(err) {
		t.Fatalf("expected part file removed after complete")
	}
	metaRel := "received/" + resumableFilePrefix + uploadID + resumableMetaSuffix
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(metaRel))); !os.IsNotExist(err) {
		t.Fatalf("expected meta file removed after complete")
	}
}

func TestResumableUploadCancelAndExpiredCleanup(t *testing.T) {
	root := t.TempDir()
	srv, err := NewServer(Options{RootDir: root, InboxDir: "received"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	// Cancel cleans up part + meta
	resp, initData := doJSONReq(t, ts, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName":    "cancel-me.bin",
		"size":        4096,
		"fingerprint": "fp-cancel",
		"target":      "dir",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("init status=%d", resp.StatusCode)
	}
	id := initData["uploadId"].(string)
	partPath := filepath.Join(root, resumableFilePrefix+id+resumablePartSuffix)
	metaPath := filepath.Join(root, resumableFilePrefix+id+resumableMetaSuffix)
	if _, err := os.Stat(partPath); err != nil {
		t.Fatalf("expected part file to exist: %v", err)
	}
	delResp, _ := doJSONReq(t, ts, http.MethodDelete, "/api/upload/resumable/"+id, nil)
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete status=%d", delResp.StatusCode)
	}
	if _, err := os.Stat(partPath); !os.IsNotExist(err) {
		t.Fatalf("expected part deleted after cancel")
	}
	if _, err := os.Stat(metaPath); !os.IsNotExist(err) {
		t.Fatalf("expected meta deleted after cancel")
	}

	// Expired cleanup removes >24h old orphan .part and expired sessions
	oldPart := filepath.Join(root, resumableFilePrefix+"old1"+resumablePartSuffix)
	if err := os.WriteFile(oldPart, []byte("stale"), 0o644); err != nil {
		t.Fatalf("write oldPart: %v", err)
	}
	oldTime := time.Now().Add(-25 * time.Hour)
	_ = os.Chtimes(oldPart, oldTime, oldTime)

	freshPart := filepath.Join(root, resumableFilePrefix+"fresh1"+resumablePartSuffix)
	if err := os.WriteFile(freshPart, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write freshPart: %v", err)
	}

	srv.resumables.scanAndCleanup(false)
	if _, err := os.Stat(oldPart); !os.IsNotExist(err) {
		t.Fatalf("expected expired oldPart removed")
	}
	if _, err := os.Stat(freshPart); err != nil {
		t.Fatalf("expected freshPart preserved: %v", err)
	}
}

func TestResumableUploadGuardsAndReloadPersistence(t *testing.T) {
	root := t.TempDir()

	// ReadOnly blocks init
	roSrv, err := NewServer(Options{RootDir: root, ReadOnly: true})
	if err != nil {
		t.Fatalf("NewServer ro: %v", err)
	}
	roTS := httptest.NewServer(roSrv.Handler())
	defer roTS.Close()
	if resp, _ := doJSONReq(t, roTS, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName": "a.bin", "size": 100, "target": "stream",
	}); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 in readonly mode, got %d", resp.StatusCode)
	}

	// DirPaused blocks target=dir but allows target=stream
	dpSrv, err := NewServer(Options{RootDir: root, DirPaused: true, InboxDir: "received"})
	if err != nil {
		t.Fatalf("NewServer dp: %v", err)
	}
	dpTS := httptest.NewServer(dpSrv.Handler())
	defer dpTS.Close()
	if resp, _ := doJSONReq(t, dpTS, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName": "dir.bin", "size": 100, "target": "dir",
	}); resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 for dir upload while dirPaused, got %d", resp.StatusCode)
	}
	// Traversal rejected
	if resp, _ := doJSONReq(t, dpTS, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName": "../evil.bin", "size": 100, "target": "stream",
	}); resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for traversal path, got %d", resp.StatusCode)
	}
	// Stream allowed while dirPaused, then survives Server reload!
	resp, initData := doJSONReq(t, dpTS, http.MethodPost, "/api/upload/resumable/init", map[string]any{
		"fileName":    "stream.bin",
		"size":        200,
		"fingerprint": "fp-reload",
		"target":      "stream",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected stream init 200 while dirPaused, got %d", resp.StatusCode)
	}
	id := initData["uploadId"].(string)
	if r, _ := putChunkReq(t, dpTS, id, 0, bytes.Repeat([]byte("A"), 100)); r.StatusCode != http.StatusOK {
		t.Fatalf("put chunk0 failed: %d", r.StatusCode)
	}

	// Simulate server restart: new Server scans existing .meta.json + .part
	srv2, err := NewServer(Options{RootDir: root, InboxDir: "received"})
	if err != nil {
		t.Fatalf("NewServer reload: %v", err)
	}
	ts2 := httptest.NewServer(srv2.Handler())
	defer ts2.Close()

	resp2, stData := doJSONReq(t, ts2, http.MethodGet, "/api/upload/resumable/"+id, nil)
	if resp2.StatusCode != http.StatusOK || int64(stData["contiguousOffset"].(float64)) != 100 {
		t.Fatalf("expected session reloaded with contiguousOffset=100, got %d %v", resp2.StatusCode, stData)
	}
	// Zip excludes temp files
	zipRawResp, err := ts2.Client().Get(ts2.URL + "/api/zip?path=received")
	if err != nil {
		t.Fatalf("zip get: %v", err)
	}
	zipBytes, _ := io.ReadAll(zipRawResp.Body)
	_ = zipRawResp.Body.Close()
	if zipRawResp.StatusCode != http.StatusOK {
		t.Fatalf("zip status=%d", zipRawResp.StatusCode)
	}
	if bytes.Contains(zipBytes, []byte(resumablePartSuffix)) || bytes.Contains(zipBytes, []byte(resumableMetaSuffix)) {
		t.Fatalf("zip must not include resumable temp files")
	}
	_, _ = doJSONReq(t, ts2, http.MethodDelete, "/api/upload/resumable/"+id, nil)
}

func TestResumableUploadInFlightProtectsTrayIdle(t *testing.T) {
	if !isTrackableActivityRequest(httptest.NewRequest(http.MethodPost, "/api/upload/resumable/init", nil)) {
		t.Fatalf("expected resumable init to count as trackable activity")
	}
	if !isTrackableActivityRequest(httptest.NewRequest(http.MethodPut, "/api/upload/resumable/abc123?offset=0", nil)) {
		t.Fatalf("expected resumable chunk PUT to count as trackable activity")
	}
	if !isTrackableActivityRequest(httptest.NewRequest(http.MethodPost, "/api/upload/resumable/abc123/complete", nil)) {
		t.Fatalf("expected resumable complete to count as trackable activity")
	}
}

func TestEmbeddedWebUIResumableGuardrails(t *testing.T) {
	appJS, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	js := string(appJS)
	for _, needle := range []string{
		"/api/upload/resumable/init",
		"computeFileFingerprint",
		"uploadResumableFile",
		"pauseTransfer",
		"resumeTransfer",
		"pickResumableChunkSize",
	} {
		if !strings.Contains(js, needle) {
			t.Fatalf("app.js missing resumable symbol %q", needle)
		}
	}
}
