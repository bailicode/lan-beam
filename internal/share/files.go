package share

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const (
	streamBufSize   = 256 * 1024 // 256KB streaming copy buffer
	maxPreviewBytes = 512 * 1024 // 512KB inline text preview cap
	errDirPausedMsg = "shared directory is paused by host"
)

var streamBufPool = sync.Pool{
	New: func() any {
		b := make([]byte, streamBufSize)
		return &b
	},
}

var unsafeInlineExtensions = map[string]bool{
	".html": true, ".htm": true, ".xhtml": true, ".shtml": true,
	".svg": true, ".svgz": true, ".xml": true, ".xsl": true,
	".js": true, ".mjs": true, ".cjs": true, ".swf": true,
}

type fileEntry struct {
	Name     string    `json:"name"`
	RelPath  string    `json:"relPath"`
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"modTime"`
	IsDir    bool      `json:"isDir"`
	MimeType string    `json:"mimeType"`
	Kind     string    `json:"kind"`
}

type breadcrumb struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (s *Server) inboxAbsDir() (string, error) {
	if s.opts.InboxDir == "" {
		return s.opts.StorageRoot, nil
	}
	abs, _, err := SafeResolve(s.opts.StorageRoot, s.opts.InboxDir)
	return abs, err
}

func (s *Server) relToRoot(absPath string) string {
	rel, err := filepath.Rel(s.opts.StorageRoot, absPath)
	if err != nil || rel == "." {
		return ""
	}
	return filepath.ToSlash(rel)
}

// resolveFileRef resolves a client-supplied relative path against the private
// storage root for live-stream attachments, and against the shared root for
// directory browsing. Both roots coincide unless StorageRoot is configured.
func (s *Server) resolveFileRef(rel string) (string, string, error) {
	key := normalizeStreamFolderKey(rel)
	if s.isStreamAccessiblePath(key) || s.isActiveStreamFolderChild(key) {
		return SafeResolve(s.opts.StorageRoot, rel)
	}
	return SafeResolve(s.opts.RootDir, rel)
}

func buildBreadcrumbs(cleanRel, lang string) []breadcrumb {
	crumbs := []breadcrumb{{Name: i18n.T(lang, "server.files.root_breadcrumb"), Path: ""}}
	if cleanRel == "" {
		return crumbs
	}
	parts := strings.Split(cleanRel, "/")
	acc := ""
	for _, p := range parts {
		if acc == "" {
			acc = p
		} else {
			acc += "/" + p
		}
		crumbs = append(crumbs, breadcrumb{Name: p, Path: acc})
	}
	return crumbs
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	if s.isDirBlockedForRequest(r) {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	reqPath := r.URL.Query().Get("path")
	absDir, cleanRel, err := SafeResolve(s.opts.RootDir, reqPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	info, err := os.Stat(absDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "directory not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "path is not a directory")
		return
	}

	dirEntries, err := os.ReadDir(absDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	query := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	sortBy := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sort")))
	order := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("order")))
	desc := order == "desc"

	entries := make([]fileEntry, 0, len(dirEntries))
	totalFiles, totalDirs := 0, 0
	for _, de := range dirEntries {
		name := de.Name()
		if cleanRel == "" && strings.EqualFold(name, MetaDirName) {
			continue
		}
		if isInternalUploadTempName(name) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(name), query) {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		isDir := fi.IsDir()
		relPath := name
		if cleanRel != "" {
			relPath = cleanRel + "/" + name
		}
		mimeType := ""
		if !isDir {
			mimeType = GuessMimeType(name)
			totalFiles++
		} else {
			totalDirs++
		}
		entries = append(entries, fileEntry{
			Name:     name,
			RelPath:  relPath,
			Size:     fi.Size(),
			ModTime:  fi.ModTime(),
			IsDir:    isDir,
			MimeType: mimeType,
			Kind:     ClassifyFile(name, mimeType, isDir),
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		var less bool
		switch sortBy {
		case "size":
			if entries[i].Size != entries[j].Size {
				less = entries[i].Size < entries[j].Size
			} else {
				less = strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
			}
		case "time":
			if !entries[i].ModTime.Equal(entries[j].ModTime) {
				less = entries[i].ModTime.Before(entries[j].ModTime)
			} else {
				less = strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
			}
		default:
			less = strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
		}
		if desc {
			return !less
		}
		return less
	})

	reqLang := resolveRequestLang(r, s.GetLanguage())
	writeJSON(w, http.StatusOK, map[string]any{
		"path":        cleanRel,
		"breadcrumbs": buildBreadcrumbs(cleanRel, reqLang),
		"entries":     entries,
		"totalFiles":  totalFiles,
		"totalDirs":   totalDirs,
	})
}

// handleStreamListFiles lists a live-stream folder attachment from the private
// storage root. It is intentionally independent of directory sharing / dir-pause,
// and only allows paths covered by a chat attachment or an active stream upload.
func (s *Server) handleStreamListFiles(w http.ResponseWriter, r *http.Request) {
	reqPath := r.URL.Query().Get("path")
	root := strings.TrimSpace(r.URL.Query().Get("root"))
	if root == "" {
		root = reqPath
	}
	rootAbs, rootClean, err := SafeResolve(s.opts.StorageRoot, root)
	if err != nil || rootClean == "" || (!s.isStreamAccessiblePath(rootClean) && !s.isActiveStreamFolderChild(rootClean)) {
		writeJSONErrorCode(w, http.StatusForbidden, "STREAM_PATH_FORBIDDEN", "stream folder not accessible")
		return
	}
	if rootInfo, statErr := os.Stat(rootAbs); statErr != nil || !rootInfo.IsDir() {
		writeJSONError(w, http.StatusNotFound, "folder not found")
		return
	}
	absDir, cleanRel, err := SafeResolve(s.opts.StorageRoot, reqPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cleanRel != rootClean && !strings.HasPrefix(cleanRel, rootClean+"/") {
		writeJSONErrorCode(w, http.StatusForbidden, "STREAM_PATH_FORBIDDEN", "path outside browsed folder")
		return
	}
	info, err := os.Stat(absDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "directory not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if !info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "path is not a directory")
		return
	}
	dirEntries, err := os.ReadDir(absDir)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	entries := make([]fileEntry, 0, len(dirEntries))
	totalFiles, totalDirs := 0, 0
	for _, de := range dirEntries {
		name := de.Name()
		if isInternalUploadTempName(name) {
			continue
		}
		fi, err := de.Info()
		if err != nil {
			continue
		}
		isDir := fi.IsDir()
		relPath := name
		if cleanRel != "" {
			relPath = cleanRel + "/" + name
		}
		mimeType := ""
		if !isDir {
			mimeType = GuessMimeType(name)
			totalFiles++
		} else {
			totalDirs++
		}
		entries = append(entries, fileEntry{
			Name:     name,
			RelPath:  relPath,
			Size:     fi.Size(),
			ModTime:  fi.ModTime(),
			IsDir:    isDir,
			MimeType: mimeType,
			Kind:     ClassifyFile(name, mimeType, isDir),
		})
	}
	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		return strings.ToLower(entries[i].Name) < strings.ToLower(entries[j].Name)
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"path":        cleanRel,
		"breadcrumbs": buildStreamBreadcrumbs(rootClean, cleanRel),
		"entries":     entries,
		"totalFiles":  totalFiles,
		"totalDirs":   totalDirs,
	})
}

func buildStreamBreadcrumbs(rootClean, cleanRel string) []breadcrumb {
	crumbs := []breadcrumb{{Name: path.Base(rootClean), Path: rootClean}}
	if cleanRel == rootClean {
		return crumbs
	}
	suffix := strings.TrimPrefix(cleanRel, rootClean+"/")
	acc := rootClean
	for _, seg := range strings.Split(suffix, "/") {
		if seg == "" {
			continue
		}
		acc += "/" + seg
		crumbs = append(crumbs, breadcrumb{Name: seg, Path: acc})
	}
	return crumbs
}

func streamToFileDetectMime(r io.Reader, dst *os.File) (written int64, mimeType string, err error) {
	bp := streamBufPool.Get().(*[]byte)
	defer streamBufPool.Put(bp)
	buf := *bp
	sniff := make([]byte, 0, 512)
	for {
		n, readErr := r.Read(buf)
		if n > 0 {
			if len(sniff) < 512 {
				need := 512 - len(sniff)
				if n < need {
					need = n
				}
				sniff = append(sniff, buf[:need]...)
			}
			nw, writeErr := dst.Write(buf[:n])
			written += int64(nw)
			if writeErr != nil {
				return written, "", writeErr
			}
			if nw != n {
				return written, "", io.ErrShortWrite
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return written, "", readErr
		}
	}
	if len(sniff) > 0 {
		mimeType = http.DetectContentType(sniff)
	}
	return written, mimeType, nil
}

func refineMimeType(filename, sniffed string) string {
	extMime := GuessMimeType(filename)
	if extMime != "application/octet-stream" {
		return extMime
	}
	if sniffed != "" {
		return sniffed
	}
	return "application/octet-stream"
}

func (s *Server) resolveUploadBase(target, dir string) (string, string, error) {
	if target == "dir" {
		return SafeResolve(s.opts.RootDir, dir)
	}
	if s.opts.InboxDir == "" {
		return s.opts.StorageRoot, "", nil
	}
	return SafeResolve(s.opts.StorageRoot, s.opts.InboxDir)
}

func (s *Server) handleUploadMultipart(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	mr, err := r.MultipartReader()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "expected multipart/form-data request: "+err.Error())
		return
	}

	target := r.URL.Query().Get("target")
	if target == "" {
		target = "stream"
	}
	dirBlocked := s.isDirBlockedForRequest(r)
	if dirBlocked && target != "stream" {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	dir := r.URL.Query().Get("dir")
	sender := strings.TrimSpace(r.URL.Query().Get("sender"))
	text := r.URL.Query().Get("text")
	pendingRelPath := ""

	baseAbs, _, err := s.resolveUploadBase(target, dir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	attachments := make([]Attachment, 0)
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "read multipart stream: "+err.Error())
			return
		}

		formName := part.FormName()
		fileName := part.FileName()
		if fileName == "" {
			val, readErr := io.ReadAll(io.LimitReader(part, 1<<20))
			_ = part.Close()
			if readErr != nil {
				writeJSONError(w, http.StatusBadRequest, "read form field: "+readErr.Error())
				return
			}
			sVal := string(val)
			switch formName {
			case "target":
				if sVal == "dir" || sVal == "stream" {
					if (dirBlocked || s.isDirBlockedForRequest(r)) && sVal != "stream" {
						for _, att := range attachments {
							if abs, _, rErr := SafeResolve(s.opts.StorageRoot, att.RelPath); rErr == nil {
								_ = os.Remove(abs)
							}
						}
						writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
						return
					}
					target = sVal
					baseAbs, _, err = s.resolveUploadBase(target, dir)
					if err != nil {
						writeJSONError(w, http.StatusBadRequest, err.Error())
						return
					}
				}
			case "dir":
				dir = sVal
				baseAbs, _, err = s.resolveUploadBase(target, dir)
				if err != nil {
					writeJSONError(w, http.StatusBadRequest, err.Error())
					return
				}
			case "sender":
				sender = strings.TrimSpace(sVal)
			case "text":
				text = sVal
			case "relpath":
				pendingRelPath = strings.TrimSpace(sVal)
			}
			continue
		}

		// File part: stream directly to disk
		targetDir := baseAbs
		targetName := fileName
		if pendingRelPath != "" {
			cleanSub, vErr := ValidateRelPath(pendingRelPath)
			pendingRelPath = ""
			if vErr != nil {
				_ = part.Close()
				writeJSONError(w, http.StatusBadRequest, vErr.Error())
				return
			}
			if cleanSub != "" {
				subDir := path.Dir(cleanSub)
				targetName = path.Base(cleanSub)
				if subDir != "." && subDir != "" {
					targetDir = filepath.Join(baseAbs, filepath.FromSlash(subDir))
					if !isWithinRoot(s.opts.StorageRoot, targetDir) && !isWithinRoot(s.opts.RootDir, targetDir) {
						_ = part.Close()
						writeJSONError(w, http.StatusBadRequest, "upload path escapes root")
						return
					}
				}
			}
		}

		f, absPath, finalName, err := ReserveUniqueFile(targetDir, targetName)
		if err != nil {
			_ = part.Close()
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}

		written, sniffed, copyErr := streamToFileDetectMime(part, f)
		_ = part.Close()
		closeErr := f.Close()
		if copyErr != nil || closeErr != nil || r.Context().Err() != nil {
			_ = os.Remove(absPath)
			msg := "upload interrupted"
			if copyErr != nil {
				msg = copyErr.Error()
			} else if closeErr != nil {
				msg = closeErr.Error()
			}
			writeJSONError(w, http.StatusBadRequest, msg)
			return
		}

		mimeType := refineMimeType(finalName, sniffed)
		attachments = append(attachments, Attachment{
			Name:     finalName,
			RelPath:  s.relToRoot(absPath),
			Size:     written,
			MimeType: mimeType,
			IsDir:    false,
			Kind:     ClassifyFile(finalName, mimeType, false),
		})
	}

	if sender == "" {
		sender = "Anonymous"
	}
	var createdMsg *Message
	if target == "stream" && (len(attachments) > 0 || strings.TrimSpace(text) != "") {
		msgType := "text"
		if len(attachments) > 0 && strings.TrimSpace(text) != "" {
			msgType = "mixed"
		} else if len(attachments) > 0 {
			msgType = "file"
		}
		m, err := s.store.Add(Message{
			Type:        msgType,
			Sender:      sender,
			SenderIP:    clientIP(r),
			ClientID:    s.senderClientID(r),
			Text:        text,
			Attachments: attachments,
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		createdMsg = &m
		s.hub.Broadcast("message.created", m)
	}
	if len(attachments) > 0 {
		s.hub.Broadcast("fs.changed", map[string]any{"path": dir})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"message":     createdMsg,
		"attachments": attachments,
	})
	s.notifyInboxUpload()
}

func (s *Server) handleUploadRaw(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	q := r.URL.Query()
	target := q.Get("target")
	if target == "" {
		target = "stream"
	}
	dir := q.Get("dir")
	exact := q.Get("exact") == "1"
	announce := q.Get("announce")
	if announce == "" {
		if target == "stream" && !exact {
			announce = "1"
		} else {
			announce = "0"
		}
	}
	dirBlocked := s.isDirBlockedForRequest(r)
	if dirBlocked && !exact && (target != "stream" || announce != "1") {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	sender := strings.TrimSpace(q.Get("sender"))
	if sender == "" {
		sender = "Anonymous"
	}

	rawName := q.Get("path")
	if rawName == "" {
		rawName = q.Get("name")
	}
	if rawName == "" {
		rawName = r.Header.Get("X-File-Name")
	}
	if rawName == "" {
		rawName = "upload.bin"
	}

	var (
		absPath   string
		finalName string
		f         *os.File
		err       error
	)

	if exact {
		var cleanRel string
		absPath, cleanRel, err = s.resolveFileRef(rawName)
		if err != nil || cleanRel == "" {
			writeJSONError(w, http.StatusBadRequest, "invalid exact upload path")
			return
		}
		if dirBlocked && !s.isActiveStreamFolderChild(cleanRel) {
			writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
			return
		}
		if err := os.MkdirAll(filepath.Dir(absPath), 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		f, err = os.OpenFile(absPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		finalName = path.Base(cleanRel)
	} else {
		baseAbs, _, rErr := s.resolveUploadBase(target, dir)
		if rErr != nil {
			writeJSONError(w, http.StatusBadRequest, rErr.Error())
			return
		}
		targetDir := baseAbs
		targetName := rawName
		if strings.ContainsAny(rawName, "/\\") {
			cleanSub, vErr := ValidateRelPath(rawName)
			if vErr != nil {
				writeJSONError(w, http.StatusBadRequest, vErr.Error())
				return
			}
			if cleanSub != "" {
				subDir := path.Dir(cleanSub)
				targetName = path.Base(cleanSub)
				if subDir != "." && subDir != "" {
					targetDir = filepath.Join(baseAbs, filepath.FromSlash(subDir))
					if !isWithinRoot(s.opts.StorageRoot, targetDir) && !isWithinRoot(s.opts.RootDir, targetDir) {
						writeJSONError(w, http.StatusBadRequest, "upload path escapes root")
						return
					}
				}
			}
		}
		f, absPath, finalName, err = ReserveUniqueFile(targetDir, targetName)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
	}

	written, sniffed, copyErr := streamToFileDetectMime(r.Body, f)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil || r.Context().Err() != nil {
		// Always close before remove (required on Windows).
		_ = os.Remove(absPath)
		msg := "upload canceled"
		if copyErr != nil {
			msg = copyErr.Error()
		} else if closeErr != nil {
			msg = closeErr.Error()
		}
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}

	mimeType := refineMimeType(finalName, sniffed)
	att := Attachment{
		Name:     finalName,
		RelPath:  s.relToRoot(absPath),
		Size:     written,
		MimeType: mimeType,
		IsDir:    false,
		Kind:     ClassifyFile(finalName, mimeType, false),
	}

	var createdMsg *Message
	if announce == "1" {
		m, err := s.store.Add(Message{
			Type:        "file",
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
		s.hub.Broadcast("message.created", m)
	}
	s.hub.Broadcast("fs.changed", map[string]any{"path": path.Dir(att.RelPath)})

	writeJSON(w, http.StatusOK, map[string]any{
		"attachment": att,
		"message":    createdMsg,
	})
	s.notifyInboxUpload()
}

func (s *Server) handleFolderInit(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	var req struct {
		FolderName string `json:"folderName"`
		Target     string `json:"target"`
		Dir        string `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Target == "" {
		req.Target = "stream"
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
	absDir, finalName, err := ReserveUniqueDir(parentAbs, req.FolderName)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	rootRel := s.relToRoot(absDir)
	if req.Target == "stream" {
		s.registerStreamFolder(rootRel)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"rootRelPath": rootRel,
		"folderName":  finalName,
	})
}

func (s *Server) handleFolderComplete(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	var req struct {
		RootRelPath string `json:"rootRelPath"`
		Sender      string `json:"sender"`
		Text        string `json:"text"`
		Target      string `json:"target"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Target == "" {
		req.Target = "stream"
	}
	absDir, cleanRel, err := s.resolveFileRef(req.RootRelPath)
	if err != nil || cleanRel == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid folder path")
		return
	}
	if s.isDirBlockedForRequest(r) && (req.Target != "stream" || !s.isActiveStreamFolder(cleanRel)) {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	info, err := os.Stat(absDir)
	if err != nil || !info.IsDir() {
		writeJSONError(w, http.StatusNotFound, "folder not found")
		return
	}

	var fileCount int
	var totalSize int64
	_ = filepath.WalkDir(absDir, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			fileCount++
			totalSize += fi.Size()
		}
		return nil
	})

	folderName := path.Base(cleanRel)
	att := Attachment{
		Name:      folderName,
		RelPath:   cleanRel,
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
			Text:        req.Text,
			Attachments: []Attachment{att},
		})
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		createdMsg = &m
		s.unregisterStreamFolder(cleanRel)
		s.hub.Broadcast("message.created", m)
	}
	s.hub.Broadcast("fs.changed", map[string]any{"path": path.Dir(cleanRel)})

	writeJSON(w, http.StatusOK, map[string]any{
		"attachment": att,
		"message":    createdMsg,
	})
	s.notifyInboxUpload()
}

func (s *Server) handleDownload(w http.ResponseWriter, r *http.Request) {
	absPath, cleanRel, err := s.resolveFileRef(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.isDirBlockedForRequest(r) && !s.isStreamAccessiblePath(cleanRel) {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	if isInternalUploadTempName(path.Base(cleanRel)) {
		writeJSONError(w, http.StatusNotFound, "file not found")
		return
	}
	f, err := os.Open(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "path is a directory; use /api/zip instead")
		return
	}

	w.Header().Set("X-Content-Type-Options", "nosniff")
	inline := r.URL.Query().Get("inline") == "1"
	ext := strings.ToLower(filepath.Ext(info.Name()))

	if inline {
		if unsafeInlineExtensions[ext] {
			// Neutralize active HTML/SVG/JS/XML content to prevent same-origin XSS.
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Security-Policy", "sandbox")
			w.Header().Set("Content-Disposition", FormatContentDisposition(info.Name(), true))
		} else {
			w.Header().Set("Content-Type", GuessMimeType(info.Name()))
			w.Header().Set("Content-Disposition", FormatContentDisposition(info.Name(), true))
		}
	} else {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", FormatContentDisposition(info.Name(), false))
	}

	if r.Method == http.MethodGet {
		action := AccessActionDownload
		if inline {
			action = AccessActionPreview
		}
		s.recordFileAccess(r, action, cleanRel, nil, info.Name(), info.Size())
	}

	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (s *Server) handlePreview(w http.ResponseWriter, r *http.Request) {
	absPath, cleanRel, err := s.resolveFileRef(r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.isDirBlockedForRequest(r) && !s.isStreamAccessiblePath(cleanRel) {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	if isInternalUploadTempName(path.Base(cleanRel)) {
		writeJSONError(w, http.StatusNotFound, "file not found")
		return
	}
	f, err := os.Open(absPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeJSONError(w, http.StatusBadRequest, "path is not a regular file")
		return
	}

	readCap := maxPreviewBytes + 1
	if info.Size() >= 0 && info.Size()+1 < int64(readCap) {
		readCap = int(info.Size()) + 1
	}
	if readCap < 1 {
		readCap = 1
	}
	buf := make([]byte, readCap)
	n, err := io.ReadFull(f, buf)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	truncated := n > maxPreviewBytes
	if truncated {
		n = maxPreviewBytes
	}
	data := buf[:n]

	if r.Method == http.MethodGet {
		s.recordFileAccess(r, AccessActionPreview, cleanRel, nil, info.Name(), info.Size())
	}

	probeLen := len(data)
	if probeLen > 8192 {
		probeLen = 8192
	}
	isBinary := bytes.IndexByte(data[:probeLen], 0) >= 0 || (len(data) > 0 && !utf8.Valid(data[:probeLen]) && len(data) <= 8192)
	mimeType := GuessMimeType(info.Name())
	if isBinary {
		writeJSON(w, http.StatusOK, map[string]any{
			"name":     info.Name(),
			"relPath":  cleanRel,
			"size":     info.Size(),
			"mimeType": mimeType,
			"binary":   true,
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"name":      info.Name(),
		"relPath":   cleanRel,
		"size":      info.Size(),
		"mimeType":  mimeType,
		"binary":    false,
		"truncated": truncated,
		"content":   string(data),
	})
}

func (s *Server) streamZipPaths(w http.ResponseWriter, r *http.Request, relPaths []string, zipFilename string) {
	type targetItem struct {
		absPath  string
		cleanRel string
		info     os.FileInfo
	}
	items := make([]targetItem, 0, len(relPaths))
	dirBlocked := s.isDirBlockedForRequest(r)
	for _, rp := range relPaths {
		abs, cleanRel, err := s.resolveFileRef(rp)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if dirBlocked && !s.isStreamAccessiblePath(cleanRel) {
			writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
			return
		}
		if isInternalUploadTempName(path.Base(cleanRel)) {
			writeJSONError(w, http.StatusForbidden, "cannot zip upload temporary file")
			return
		}
		info, err := os.Stat(abs)
		if err != nil {
			writeJSONError(w, http.StatusNotFound, "path not found: "+cleanRel)
			return
		}
		items = append(items, targetItem{absPath: abs, cleanRel: cleanRel, info: info})
	}
	if len(items) == 0 {
		writeJSONError(w, http.StatusBadRequest, "no paths provided")
		return
	}

	if r.Method == http.MethodGet || r.Method == http.MethodPost {
		paths := make([]string, 0, len(items))
		for _, it := range items {
			if it.cleanRel != "" {
				paths = append(paths, it.cleanRel)
			}
		}
		relPath := ""
		displayName := zipFilename
		if len(items) == 1 {
			relPath = items[0].cleanRel
			if relPath != "" {
				displayName = path.Base(relPath) + ".zip"
			}
		} else {
			if len(paths) > 0 {
				relPath = paths[0]
			}
			hostLang := s.GetLanguage()
			count := len(items)
			if hostLang != i18n.LangZH && count > 1 {
				count--
			}
			displayName = i18n.T(hostLang, "server.files.zip_multi", path.Base(items[0].cleanRel), count)
		}
		s.recordFileAccess(r, AccessActionZip, relPath, paths, displayName, 0)
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", FormatContentDisposition(zipFilename, false))
	w.Header().Set("X-Content-Type-Options", "nosniff")

	zw := zip.NewWriter(w)
	defer zw.Close()

	bp := streamBufPool.Get().(*[]byte)
	defer streamBufPool.Put(bp)
	copyBuf := *bp
	writtenEntries := make(map[string]bool)

	addFile := func(absPath, entryName string, info os.FileInfo) error {
		if writtenEntries[entryName] {
			return nil
		}
		writtenEntries[entryName] = true
		hdr, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		hdr.Name = entryName
		if IsAlreadyCompressed(info.Name()) {
			hdr.Method = zip.Store
		} else {
			hdr.Method = zip.Deflate
		}
		ew, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		f, err := os.Open(absPath)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.CopyBuffer(ew, f, copyBuf)
		return err
	}

	addDirEntry := func(entryName string) error {
		if entryName == "" || entryName == "/" {
			return nil
		}
		if !strings.HasSuffix(entryName, "/") {
			entryName += "/"
		}
		if writtenEntries[entryName] {
			return nil
		}
		writtenEntries[entryName] = true
		_, err := zw.Create(entryName)
		return err
	}

	for _, item := range items {
		if r.Context().Err() != nil {
			return
		}
		if !item.info.IsDir() {
			_ = addFile(item.absPath, path.Base(item.cleanRel), item.info)
			continue
		}
		basePrefix := ""
		if item.cleanRel != "" {
			basePrefix = path.Base(item.cleanRel)
		}
		_ = filepath.WalkDir(item.absPath, func(p string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil || r.Context().Err() != nil {
				return walkErr
			}
			// Skip internal metadata directory
			relToItem, err := filepath.Rel(item.absPath, p)
			if err != nil {
				return nil
			}
			relSlash := filepath.ToSlash(relToItem)
			if item.cleanRel == "" && (strings.EqualFold(relSlash, MetaDirName) || strings.HasPrefix(strings.ToLower(relSlash), MetaDirName+"/")) {
				if d.IsDir() {
					return filepath.SkipDir
				}
				return nil
			}
			if !d.IsDir() && isInternalUploadTempName(d.Name()) {
				return nil
			}
			// Guard against symlinks pointing outside shared root
			if d.Type()&os.ModeSymlink != 0 {
				evalP, evalErr := filepath.EvalSymlinks(p)
				if evalErr != nil || (!isWithinRoot(s.opts.RootDir, evalP) && !isWithinRoot(s.opts.StorageRoot, evalP)) {
					return nil
				}
			}
			entryName := relSlash
			if relSlash == "." {
				entryName = basePrefix
			} else if basePrefix != "" {
				entryName = basePrefix + "/" + relSlash
			}
			if d.IsDir() {
				if entryName != "" {
					return addDirEntry(entryName)
				}
				return nil
			}
			fi, err := d.Info()
			if err != nil || !fi.Mode().IsRegular() {
				return nil
			}
			return addFile(p, entryName, fi)
		})
	}
}

func (s *Server) handleZipGet(w http.ResponseWriter, r *http.Request) {
	reqPath := r.URL.Query().Get("path")
	_, cleanRel, err := SafeResolve(s.opts.RootDir, reqPath)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	zipName := filepath.Base(s.opts.RootDir) + ".zip"
	if cleanRel != "" {
		zipName = path.Base(cleanRel) + ".zip"
	}
	s.streamZipPaths(w, r, []string{cleanRel}, zipName)
}

func (s *Server) handleZipPost(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	zipName := "lanbeam-files.zip"
	if len(req.Paths) == 1 && strings.TrimSpace(req.Paths[0]) != "" {
		zipName = path.Base(strings.ReplaceAll(req.Paths[0], "\\", "/")) + ".zip"
	}
	s.streamZipPaths(w, r, req.Paths, zipName)
}

func (s *Server) handleMkdir(w http.ResponseWriter, r *http.Request) {
	if s.isDirBlockedForRequest(r) {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	var req struct {
		Path string `json:"path"`
		Name string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if err := SanitizeSegment(name); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.EqualFold(name, MetaDirName) {
		writeJSONError(w, http.StatusBadRequest, "reserved directory name")
		return
	}
	parentAbs, parentRel, err := SafeResolve(s.opts.RootDir, req.Path)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	targetAbs := filepath.Join(parentAbs, name)
	if !isWithinRoot(s.opts.RootDir, targetAbs) {
		writeJSONError(w, http.StatusBadRequest, "path escapes shared root")
		return
	}
	if err := os.Mkdir(targetAbs, 0o755); err != nil {
		if os.IsExist(err) {
			writeJSONError(w, http.StatusConflict, "folder already exists")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	createdRel := name
	if parentRel != "" {
		createdRel = parentRel + "/" + name
	}
	s.hub.Broadcast("fs.changed", map[string]any{"path": parentRel})
	writeJSON(w, http.StatusCreated, map[string]any{
		"name":    name,
		"relPath": createdRel,
	})
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	if s.isDirBlockedForRequest(r) {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	if !s.opts.AllowDelete {
		writeJSONErrorCode(w, http.StatusForbidden, "DELETE_DISABLED", "physical file deletion is disabled (restart with --allow-delete to enable)")
		return
	}
	absPath, cleanRel, err := SafeResolve(s.opts.RootDir, r.URL.Query().Get("path"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if cleanRel == "" {
		writeJSONError(w, http.StatusForbidden, "cannot delete shared root directory")
		return
	}
	if isInternalUploadTempName(path.Base(cleanRel)) {
		writeJSONError(w, http.StatusForbidden, "cannot delete active upload temporary file")
		return
	}
	if _, err := os.Stat(absPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, "file not found")
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.RemoveAll(absPath); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	parent := path.Dir(cleanRel)
	if parent == "." {
		parent = ""
	}
	s.hub.Broadcast("fs.changed", map[string]any{"path": parent})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": cleanRel})
}
