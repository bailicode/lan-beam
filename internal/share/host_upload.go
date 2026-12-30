package share

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// handleHostUploadFolder copies a folder selected through the desktop's native
// directory picker into the stream inbox or shared directory. Running the copy
// on the host avoids Chromium's native <input webkitdirectory> upload prompt.
func (s *Server) handleHostUploadFolder(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	var req struct {
		Path   string `json:"path"`
		Target string `json:"target"`
		Dir    string `json:"dir"`
		Sender string `json:"sender"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Target == "" {
		req.Target = "stream"
	}
	if req.Target != "stream" && req.Target != "dir" {
		writeJSONError(w, http.StatusBadRequest, "invalid upload target")
		return
	}
	src := strings.TrimSpace(req.Path)
	if !filepath.IsAbs(src) || strings.ContainsRune(src, '\x00') {
		writeJSONError(w, http.StatusBadRequest, "folder path must be absolute")
		return
	}
	resolvedSrc, err := filepath.EvalSymlinks(filepath.Clean(src))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "folder not accessible")
		return
	}
	info, err := os.Stat(resolvedSrc)
	if err != nil || !info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "folder not found")
		return
	}
	// Never recurse when the source is one of the server's own storage roots.
	if isWithinRoot(s.opts.StorageRoot, resolvedSrc) || (s.opts.RootDir != "" && isWithinRoot(s.opts.RootDir, resolvedSrc)) {
		writeJSONError(w, http.StatusBadRequest, "cannot upload a storage root into itself")
		return
	}
	if s.isDirBlockedForRequest(r) && req.Target != "stream" {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}

	parentAbs, _, err := s.resolveUploadBase(req.Target, req.Dir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	dstAbs, finalName, err := ReserveUniqueDir(parentAbs, filepath.Base(resolvedSrc))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	rootRel := s.relToRoot(dstAbs)
	if req.Target == "stream" {
		s.registerStreamFolder(rootRel)
	}
	success := false
	defer func() {
		if !success {
			if req.Target == "stream" {
				s.unregisterStreamFolder(rootRel)
			}
			_ = os.RemoveAll(dstAbs)
		}
	}()

	var fileCount int
	var totalSize int64
	err = filepath.WalkDir(resolvedSrc, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, relErr := filepath.Rel(resolvedSrc, p)
		if relErr != nil {
			return relErr
		}
		if rel == "." {
			return nil
		}
		// Skip symlinks so a picked folder cannot leak files from outside it.
		if d.Type()&fs.ModeSymlink != 0 {
			return nil
		}
		cleanRel, vErr := ValidateRelPath(filepath.ToSlash(rel))
		if vErr != nil || cleanRel == "" {
			return fmt.Errorf("unsafe relative path %q", rel)
		}
		targetPath := filepath.Join(dstAbs, filepath.FromSlash(cleanRel))
		if d.IsDir() {
			return os.MkdirAll(targetPath, 0o755)
		}
		if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
			return err
		}
		srcFile, err := os.Open(p)
		if err != nil {
			return err
		}
		defer srcFile.Close()
		dstFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(dstFile, srcFile)
		closeErr := dstFile.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		fileCount++
		if fi, err := d.Info(); err == nil {
			totalSize += fi.Size()
		}
		return nil
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	att := Attachment{
		Name:      finalName,
		RelPath:   rootRel,
		Size:      totalSize,
		MimeType:  "inode/directory",
		IsDir:     true,
		FileCount: fileCount,
		Kind:      "folder",
	}
	var createdMsg *Message
	if req.Target == "stream" {
		sender := strings.TrimSpace(req.Sender)
		if sender == "" {
			sender = "Anonymous"
		}
		m, err := s.store.Add(Message{
			Type:        "folder",
			Sender:      sender,
			SenderIP:    clientIP(r),
			ClientID:    s.senderClientID(r),
			Attachments: []Attachment{att},
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		createdMsg = &m
		s.unregisterStreamFolder(rootRel)
		s.hub.Broadcast("message.created", m)
	}
	s.hub.Broadcast("fs.changed", map[string]any{"path": path.Dir(rootRel)})
	success = true
	writeJSON(w, http.StatusOK, map[string]any{
		"attachment":  att,
		"message":     createdMsg,
		"rootRelPath": rootRel,
	})
	s.notifyInboxUpload()
}
