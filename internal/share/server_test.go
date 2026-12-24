package share

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type failingReader struct {
	prefix []byte
	sent   bool
}

func (f *failingReader) Read(p []byte) (int, error) {
	if !f.sent {
		f.sent = true
		n := copy(p, f.prefix)
		return n, nil
	}
	return 0, errors.New("simulated network drop")
}

func newTestServer(t *testing.T, opts Options) (*Server, *httptest.Server, string) {
	t.Helper()
	if opts.RootDir == "" {
		opts.RootDir = t.TempDir()
	}
	if opts.InboxDir == "" {
		opts.InboxDir = "received"
	}
	srv, err := NewServer(opts)
	if err != nil {
		t.Fatalf("NewServer failed: %v", err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(func() {
		srv.hub.Close()
		ts.Close()
	})
	return srv, ts, opts.RootDir
}

func TestMessagesAndPersistRecovery(t *testing.T) {
	root := t.TempDir()
	_, ts1, _ := newTestServer(t, Options{RootDir: root, Persist: true})

	// JSON message
	resp, err := http.Post(ts1.URL+"/api/messages", "application/json", strings.NewReader(`{"text":"hello json","sender":"Alice"}`))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST json message status = %d, want 201", resp.StatusCode)
	}
	var m1 Message
	_ = json.NewDecoder(resp.Body).Decode(&m1)
	_ = resp.Body.Close()

	// Plain-text curl -d style message
	resp, err = http.Post(ts1.URL+"/api/messages?sender=CLI", "application/x-www-form-urlencoded", strings.NewReader("hello from curl"))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST plain message status = %d, want 201", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Verify .lanbeam is hidden from directory listing
	resp, err = http.Get(ts1.URL + "/api/files")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Entries []fileEntry `json:"entries"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listing)
	_ = resp.Body.Close()
	for _, e := range listing.Entries {
		if e.Name == MetaDirName {
			t.Fatalf("expected %s to be hidden from /api/files", MetaDirName)
		}
	}

	// Simulate restart with Persist: true
	_, ts2, _ := newTestServer(t, Options{RootDir: root, Persist: true})
	resp, err = http.Get(ts2.URL + "/api/messages")
	if err != nil {
		t.Fatal(err)
	}
	var listRes struct {
		Messages []Message `json:"messages"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&listRes)
	_ = resp.Body.Close()
	if len(listRes.Messages) != 2 {
		t.Fatalf("restored %d messages, want 2", len(listRes.Messages))
	}
	if listRes.Messages[0].Text != "hello json" || listRes.Messages[1].Text != "hello from curl" {
		t.Fatalf("unexpected restored messages: %+v", listRes.Messages)
	}

	// Delete one message
	req, _ := http.NewRequest(http.MethodDelete, ts2.URL+"/api/messages/"+m1.ID, nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE message status = %d, want 200", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Clear remaining
	req, _ = http.NewRequest(http.MethodDelete, ts2.URL+"/api/messages", nil)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE all messages status = %d, want 200", resp.StatusCode)
	}
	_ = resp.Body.Close()
}

func TestMultipartUploadAndDuplicateRename(t *testing.T) {
	_, ts, root := newTestServer(t, Options{})

	// Verify inbox directory is lazily created (does not exist before upload)
	inboxPath := filepath.Join(root, "received")
	if _, err := os.Stat(inboxPath); !os.IsNotExist(err) {
		t.Fatalf("expected received/ to not exist before upload")
	}

	uploadOnce := func(filename, content string) Attachment {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("sender", "Tester")
		fw, err := mw.CreateFormFile("file", filename)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.WriteString(fw, content)
		_ = mw.Close()

		resp, err := http.Post(ts.URL+"/api/upload", mw.FormDataContentType(), &buf)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(resp.Body)
			t.Fatalf("upload failed: %d %s", resp.StatusCode, body)
		}
		var res struct {
			Attachments []Attachment `json:"attachments"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			t.Fatal(err)
		}
		if len(res.Attachments) != 1 {
			t.Fatalf("expected 1 attachment, got %d", len(res.Attachments))
		}
		return res.Attachments[0]
	}

	a1 := uploadOnce("hello.txt", "first")
	a2 := uploadOnce("hello.txt", "second")
	if a1.Name != "hello.txt" || a2.Name != "hello (1).txt" {
		t.Fatalf("unexpected names: %q, %q", a1.Name, a2.Name)
	}
	b1, _ := os.ReadFile(filepath.Join(inboxPath, "hello.txt"))
	b2, _ := os.ReadFile(filepath.Join(inboxPath, "hello (1).txt"))
	if string(b1) != "first" || string(b2) != "second" {
		t.Fatalf("file contents mismatch: %q, %q", b1, b2)
	}
}

func TestRawUploadAndAbortCleanup(t *testing.T) {
	srv, ts, root := newTestServer(t, Options{})

	// Successful raw upload
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/upload/raw?name=installer.bin&sender=PC", bytes.NewReader([]byte("0123456789abcdef")))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("raw upload status = %d, want 200", resp.StatusCode)
	}
	_ = resp.Body.Close()

	// Simulated mid-stream read error directly against handler should delete half-written file
	abortReq := httptest.NewRequest(http.MethodPut, "/api/upload/raw?name=broken.bin&sender=PC", &failingReader{prefix: []byte("partial-data")})
	abortReq.RemoteAddr = "127.0.0.1:50000"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, abortReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 on failed raw upload, got %d", rec.Code)
	}
	if _, err := os.Stat(filepath.Join(root, "received", "broken.bin")); !os.IsNotExist(err) {
		t.Fatalf("expected broken.bin to be cleaned up after interrupted upload")
	}
}

func TestFolderUploadAndStreamingZip(t *testing.T) {
	_, ts, root := newTestServer(t, Options{})

	// 1. Init folder
	resp, err := http.Post(ts.URL+"/api/upload/folder/init", "application/json", strings.NewReader(`{"folderName":"myproj","target":"stream"}`))
	if err != nil {
		t.Fatal(err)
	}
	var initRes struct {
		RootRelPath string `json:"rootRelPath"`
		FolderName  string `json:"folderName"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&initRes)
	_ = resp.Body.Close()
	if initRes.FolderName != "myproj" || initRes.RootRelPath != "received/myproj" {
		t.Fatalf("unexpected folder init: %+v", initRes)
	}

	// Create empty subdir on disk to verify zip preserves empty directories
	if err := os.MkdirAll(filepath.Join(root, "received", "myproj", "empty_dir"), 0o755); err != nil {
		t.Fatal(err)
	}

	// 2. Upload nested files
	files := map[string]string{
		"received/myproj/readme.txt":      "hello project",
		"received/myproj/sub/nested.json": `{"ok":true}`,
	}
	for rel, content := range files {
		req, _ := http.NewRequest(http.MethodPut, ts.URL+"/api/upload/raw?exact=1&announce=0&path="+url.QueryEscape(rel), strings.NewReader(content))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("nested upload %s status = %d", rel, resp.StatusCode)
		}
		_ = resp.Body.Close()
	}

	// 3. Complete folder
	completeBody, _ := json.Marshal(map[string]string{
		"rootRelPath": initRes.RootRelPath,
		"sender":      "Mac",
		"target":      "stream",
	})
	resp, err = http.Post(ts.URL+"/api/upload/folder/complete", "application/json", bytes.NewReader(completeBody))
	if err != nil {
		t.Fatal(err)
	}
	var compRes struct {
		Message Message `json:"message"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&compRes)
	_ = resp.Body.Close()
	if compRes.Message.Type != "folder" || len(compRes.Message.Attachments) != 1 {
		t.Fatalf("expected single folder card, got %+v", compRes.Message)
	}
	if compRes.Message.Attachments[0].FileCount != 2 {
		t.Fatalf("fileCount = %d, want 2", compRes.Message.Attachments[0].FileCount)
	}

	// 4. Download streaming zip and verify contents
	resp, err = http.Get(ts.URL + "/api/zip?path=" + url.QueryEscape("received/myproj"))
	if err != nil {
		t.Fatal(err)
	}
	zipBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()

	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
	got := make(map[string]string)
	hasEmptyDir := false
	for _, zf := range zr.File {
		if zf.Name == "myproj/empty_dir/" {
			hasEmptyDir = true
			continue
		}
		if zf.FileInfo().IsDir() {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		got[zf.Name] = string(data)
	}
	if got["myproj/readme.txt"] != "hello project" || got["myproj/sub/nested.json"] != `{"ok":true}` {
		t.Fatalf("zip contents mismatch: %+v", got)
	}
	if !hasEmptyDir {
		t.Fatalf("expected empty_dir entry in zip archive")
	}

	// 5. Multi-select POST /api/zip
	resp, err = http.Post(ts.URL+"/api/zip", "application/json", strings.NewReader(`{"paths":["received/myproj/readme.txt","received/myproj/sub/nested.json"]}`))
	if err != nil {
		t.Fatal(err)
	}
	multiZip, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	mzr, err := zip.NewReader(bytes.NewReader(multiZip), int64(len(multiZip)))
	if err != nil {
		t.Fatalf("invalid multi-select zip: %v", err)
	}
	if len(mzr.File) != 2 {
		t.Fatalf("multi-select zip file count = %d, want 2", len(mzr.File))
	}
}

func TestRangeDownloadAndInlineXSSProtection(t *testing.T) {
	_, ts, root := newTestServer(t, Options{})
	_ = os.WriteFile(filepath.Join(root, "data.bin"), []byte("ABCDEFGHIJKLMNOPQRSTUVWXYZ"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "evil.html"), []byte("<script>alert(1)</script>"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "evil.svg"), []byte(`<svg onload="alert(1)"/>`), 0o644)

	// Range request
	req, _ := http.NewRequest(http.MethodGet, ts.URL+"/api/download?path=data.bin", nil)
	req.Header.Set("Range", "bytes=0-9")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent || string(body) != "ABCDEFGHIJ" {
		t.Fatalf("range response = %d %q, want 206 ABCDEFGHIJ", resp.StatusCode, string(body))
	}

	// XSS neutralization on inline HTML and SVG
	for _, f := range []string{"evil.html", "evil.svg"} {
		resp, err := http.Get(ts.URL + "/api/download?inline=1&path=" + f)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
			t.Errorf("%s inline Content-Type = %q, want text/plain", f, ct)
		}
		if nosniff := resp.Header.Get("X-Content-Type-Options"); nosniff != "nosniff" {
			t.Errorf("%s missing X-Content-Type-Options: nosniff", f)
		}
		if csp := resp.Header.Get("Content-Security-Policy"); csp != "sandbox" {
			t.Errorf("%s Content-Security-Policy = %q, want sandbox", f, csp)
		}
	}
}

func TestSSERealtimeBroadcast(t *testing.T) {
	_, ts, _ := newTestServer(t, Options{})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events?name=TestDevice", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	events := make(chan string, 16)
	go func() {
		scanner := bufio.NewScanner(resp.Body)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event: ") {
				events <- strings.TrimPrefix(line, "event: ")
			}
		}
	}()

	waitEvent := func(want string) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case ev := <-events:
				if ev == want {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for SSE event %q", want)
			}
		}
	}

	waitEvent("connected")

	// Send message and verify SSE broadcast
	_, err = http.Post(ts.URL+"/api/messages", "application/json", strings.NewReader(`{"text":"ping sse"}`))
	if err != nil {
		t.Fatal(err)
	}
	waitEvent("message.created")

	// Create folder and verify fs.changed broadcast
	_, err = http.Post(ts.URL+"/api/mkdir", "application/json", strings.NewReader(`{"path":"","name":"sse-dir"}`))
	if err != nil {
		t.Fatal(err)
	}
	waitEvent("fs.changed")
}

func TestPermissionsAndPINMatrix(t *testing.T) {
	// 1. Default AllowDelete=false
	_, tsDefault, rootDefault := newTestServer(t, Options{})
	_ = os.WriteFile(filepath.Join(rootDefault, "keep.txt"), []byte("keep"), 0o644)
	delReq, _ := http.NewRequest(http.MethodDelete, tsDefault.URL+"/api/files?path=keep.txt", nil)
	resp, err := http.DefaultClient.Do(delReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("default DELETE status = %d, want 403", resp.StatusCode)
	}

	// 2. AllowDelete=true
	_, tsDel, rootDel := newTestServer(t, Options{AllowDelete: true})
	_ = os.WriteFile(filepath.Join(rootDel, "temp.txt"), []byte("bye"), 0o644)
	delRootReq, _ := http.NewRequest(http.MethodDelete, tsDel.URL+"/api/files?path=", nil)
	resp, _ = http.DefaultClient.Do(delRootReq)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("DELETE root status = %d, want 403", resp.StatusCode)
	}
	delReq, _ = http.NewRequest(http.MethodDelete, tsDel.URL+"/api/files?path=temp.txt", nil)
	resp, _ = http.DefaultClient.Do(delReq)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("allowed DELETE status = %d, want 200", resp.StatusCode)
	}

	// 3. ReadOnly=true blocks all writes
	_, tsRO, rootRO := newTestServer(t, Options{ReadOnly: true, AllowDelete: true})
	_ = os.WriteFile(filepath.Join(rootRO, "ro.txt"), []byte("readonly"), 0o644)
	writeTests := []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodPost, "/api/messages", `{"text":"nope"}`},
		{http.MethodPut, "/api/upload/raw?name=x.bin", "nope"},
		{http.MethodPost, "/api/mkdir", `{"path":"","name":"x"}`},
		{http.MethodDelete, "/api/files?path=ro.txt", ""},
	}
	for _, wt := range writeTests {
		req, _ := http.NewRequest(wt.method, tsRO.URL+wt.path, strings.NewReader(wt.body))
		if wt.method == http.MethodPost {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("ReadOnly %s %s status = %d, want 403", wt.method, wt.path, resp.StatusCode)
		}
	}
	// Read still works
	resp, _ = http.Get(tsRO.URL + "/api/download?path=ro.txt")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("ReadOnly download status = %d, want 200", resp.StatusCode)
	}

	// 4. PIN authentication
	_, tsPIN, _ := newTestServer(t, Options{PIN: "8899"})
	resp, _ = http.Get(tsPIN.URL + "/api/messages")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauth /api/messages status = %d, want 401", resp.StatusCode)
	}
	// Wrong PIN
	resp, _ = http.Post(tsPIN.URL+"/api/auth", "application/json", strings.NewReader(`{"pin":"0000"}`))
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong PIN status = %d, want 401", resp.StatusCode)
	}
	// Correct PIN via cookie
	resp, _ = http.Post(tsPIN.URL+"/api/auth", "application/json", strings.NewReader(`{"pin":"8899"}`))
	cookies := resp.Cookies()
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || len(cookies) == 0 {
		t.Fatalf("valid PIN login failed: status=%d cookies=%d", resp.StatusCode, len(cookies))
	}
	req, _ := http.NewRequest(http.MethodGet, tsPIN.URL+"/api/messages", nil)
	req.AddCookie(cookies[0])
	resp, _ = http.DefaultClient.Do(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("cookie-authenticated request status = %d, want 200", resp.StatusCode)
	}
	// Header PIN
	req, _ = http.NewRequest(http.MethodGet, tsPIN.URL+"/api/messages", nil)
	req.Header.Set("X-LanBeam-Pin", "8899")
	resp, _ = http.DefaultClient.Do(req)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("header PIN request status = %d, want 200", resp.StatusCode)
	}
	// Query PIN
	resp, _ = http.Get(tsPIN.URL + "/api/messages?pin=8899")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("query PIN request status = %d, want 200", resp.StatusCode)
	}
}

func TestListenWithFallback(t *testing.T) {
	ln1, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln1.Close()
	occupied := ln1.Addr().(*net.TCPAddr).Port

	ln2, port2, err := ListenWithFallback("127.0.0.1", occupied, 10)
	if err != nil {
		t.Fatalf("ListenWithFallback failed: %v", err)
	}
	defer ln2.Close()
	if port2 == occupied || port2 < occupied {
		t.Fatalf("expected fallback port > %d, got %d", occupied, port2)
	}
}

func TestListenWithFallbackSequentialThenRandom(t *testing.T) {
	if DefaultPort != 7010 {
		t.Fatalf("DefaultPort = %d, want 7010", DefaultPort)
	}
	if DefaultPortFallbackAttempts != 3 {
		t.Fatalf("DefaultPortFallbackAttempts = %d, want 3", DefaultPortFallbackAttempts)
	}

	// Probe dynamically for 3 consecutive free ports so the test never flakes.
	var base int
	var lns []net.Listener
	for cand := 41000; cand < 45000; cand += 3 {
		var opened []net.Listener
		ok := true
		for i := 0; i < 3; i++ {
			ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cand+i))
			if err != nil {
				ok = false
				break
			}
			opened = append(opened, ln)
		}
		if ok {
			base = cand
			lns = opened
			break
		}
		for _, ln := range opened {
			_ = ln.Close()
		}
	}
	if base == 0 {
		t.Fatal("could not find 3 consecutive free ports for fallback test")
	}
	defer func() {
		for _, ln := range lns {
			if ln != nil {
				_ = ln.Close()
			}
		}
	}()

	// 1. Only base is occupied; base+1 is free -> returns base+1.
	_ = lns[1].Close()
	lns[1] = nil
	_ = lns[2].Close()
	lns[2] = nil

	lnSeq, portSeq, err := ListenWithFallback("127.0.0.1", base, DefaultPortFallbackAttempts)
	if err != nil {
		t.Fatalf("sequential ListenWithFallback failed: %v", err)
	}
	_ = lnSeq.Close()
	if portSeq != base+1 {
		t.Fatalf("sequential fallback port = %d, want %d", portSeq, base+1)
	}

	// 2. base, base+1, base+2 are all occupied -> falls back to random free port.
	var err2 error
	lns[1], err2 = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", base+1))
	if err2 != nil {
		t.Fatalf("re-bind base+1 failed: %v", err2)
	}
	lns[2], err2 = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", base+2))
	if err2 != nil {
		t.Fatalf("re-bind base+2 failed: %v", err2)
	}

	lnRand, portRand, err := ListenWithFallback("127.0.0.1", base, DefaultPortFallbackAttempts)
	if err != nil {
		t.Fatalf("random fallback ListenWithFallback failed: %v", err)
	}
	defer lnRand.Close()
	if portRand <= 0 || portRand == base || portRand == base+1 || portRand == base+2 {
		t.Fatalf("expected random port outside [%d..%d], got %d", base, base+2, portRand)
	}
}

func TestSSERealtimeBroadcastWithDebug(t *testing.T) {
	srv, ts, _ := newTestServer(t, Options{Debug: true})
	srv.SetFirewallReport(FirewallReport{
		Blocked:     true,
		Profile:     "Public",
		Reason:      "test firewall block",
		FixCommands: []string{"netsh advfirewall ..."},
	})
	respInfo, err := http.Get(ts.URL + "/api/info")
	if err != nil {
		t.Fatal(err)
	}
	var info struct {
		Title    string         `json:"title"`
		Firewall FirewallReport `json:"firewall"`
	}
	_ = json.NewDecoder(respInfo.Body).Decode(&info)
	_ = respInfo.Body.Close()
	if info.Title != "LanBeam · 局域网快传" {
		t.Fatalf("default title = %q, want LanBeam · 局域网快传", info.Title)
	}
	if !info.Firewall.Blocked || info.Firewall.Reason != "test firewall block" {
		t.Fatalf("expected firewall report in /api/info, got %+v", info.Firewall)
	}

	logoResp, err := http.Get(ts.URL + "/logo.svg")
	if err != nil {
		t.Fatal(err)
	}
	logoBody, _ := io.ReadAll(logoResp.Body)
	_ = logoResp.Body.Close()
	logoStr := string(logoBody)
	if logoResp.StatusCode != http.StatusOK || !strings.Contains(logoStr, "<svg") {
		t.Fatalf("GET /logo.svg failed: status=%d len=%d", logoResp.StatusCode, len(logoBody))
	}
	if !strings.Contains(logoStr, `viewBox="0 0 160 160"`) {
		t.Fatalf("GET /logo.svg does not match expected new logo viewBox 0 0 160 160")
	}
	for _, legacy := range []string{`<rect width="100" height="100"`, `ring-gold`, `#FFE116`} {
		if strings.Contains(logoStr, legacy) {
			t.Fatalf("GET /logo.svg still contains legacy marker %q", legacy)
		}
	}

	favResp, err := http.Get(ts.URL + "/favicon.ico")
	if err != nil {
		t.Fatal(err)
	}
	favBody, _ := io.ReadAll(favResp.Body)
	_ = favResp.Body.Close()
	if favResp.StatusCode != http.StatusOK || len(favBody) < 6 || favBody[0] != 0 || favBody[1] != 0 || favBody[2] != 1 || favBody[3] != 0 {
		t.Fatalf("GET /favicon.ico failed or invalid ICO header: status=%d len=%d", favResp.StatusCode, len(favBody))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events?name=DebugPeer", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	scanner := bufio.NewScanner(resp.Body)
	for scanner.Scan() {
		if strings.HasPrefix(scanner.Text(), "event: connected") {
			return
		}
	}
	t.Fatal("did not receive connected SSE event with Debug=true")
}

func TestQRCacheAndStoreMemoryHygieneAndSmallPreview(t *testing.T) {
	srv, ts, root := newTestServer(t, Options{})

	// QR cache returns valid, identical SVG and populates cache.
	svg1, err := srv.cachedQRSVG("http://192.168.1.5:7010")
	if err != nil || !strings.HasPrefix(svg1, "<svg") || !strings.HasSuffix(svg1, "</svg>") {
		t.Fatalf("cachedQRSVG first call invalid: err=%v len=%d", err, len(svg1))
	}
	svg2, err := srv.cachedQRSVG("http://192.168.1.5:7010")
	if err != nil || svg2 != svg1 {
		t.Fatalf("cachedQRSVG second call mismatch: err=%v", err)
	}

	// MessageStore Delete zeros vacated tail slot and Clear drops backing references.
	m1, err := srv.store.Add(Message{Type: "text", Text: "first"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := srv.store.Add(Message{Type: "text", Text: "second"}); err != nil {
		t.Fatal(err)
	}
	if !srv.store.Delete(m1.ID) {
		t.Fatal("expected Delete(m1) to succeed")
	}
	if got := srv.store.List(); len(got) != 1 || got[0].Text != "second" {
		t.Fatalf("unexpected messages after Delete: %+v", got)
	}
	if err := srv.store.Clear(); err != nil {
		t.Fatal(err)
	}
	if got := srv.store.List(); len(got) != 0 {
		t.Fatalf("expected 0 messages after Clear, got %d", len(got))
	}

	// Small-file preview uses tight buffer without losing content.
	const sample = "hello compact preview"
	if err := os.WriteFile(filepath.Join(root, "tiny.txt"), []byte(sample), 0o644); err != nil {
		t.Fatal(err)
	}
	resp, err := http.Get(ts.URL + "/api/preview?path=tiny.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /api/preview tiny.txt = %d, want 200", resp.StatusCode)
	}
	var payload map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if payload["content"] != sample || payload["truncated"] != false {
		t.Fatalf("unexpected tiny preview payload: %+v", payload)
	}
}

func TestServerRejectsNonLANClientIPs(t *testing.T) {
	srv, _, _ := newTestServer(t, Options{})
	h := srv.Handler()
	for _, remote := range []string{"8.8.8.8:44444", "1.1.1.1:55555", "198.18.0.2:12345", "100.64.0.9:12345", "[2001:4860:4860::8888]:12345"} {
		req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
		req.RemoteAddr = remote
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("remote %s GET /api/info = %d, want 403", remote, rec.Code)
		}
	}
	reqLAN := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	reqLAN.RemoteAddr = "192.168.1.22:44444"
	recLAN := httptest.NewRecorder()
	h.ServeHTTP(recLAN, reqLAN)
	if recLAN.Code != http.StatusOK {
		t.Fatalf("RFC1918 LAN GET /api/info = %d, want 200", recLAN.Code)
	}
}
