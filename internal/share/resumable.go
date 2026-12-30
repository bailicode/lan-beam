package share

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const (
	resumableFilePrefix       = ".lanbeam-up-"
	resumablePartSuffix       = ".lanbeam.part"
	resumableMetaSuffix       = ".lanbeam.meta.json"
	defaultResumableChunkSize = 8 * 1024 * 1024
	minResumableChunkSize     = 256 * 1024
	maxResumableChunkSize     = 32 * 1024 * 1024
	resumableTTL              = 24 * time.Hour
	resumableCleanupInterval  = 10 * time.Minute
)

func isInternalUploadTempName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.HasSuffix(lower, resumablePartSuffix) || strings.HasSuffix(lower, resumableMetaSuffix)
}

type byteRange struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
}

func mergeByteRanges(ranges []byteRange) []byteRange {
	if len(ranges) == 0 {
		return nil
	}
	valid := make([]byteRange, 0, len(ranges))
	for _, r := range ranges {
		if r.End > r.Start && r.Start >= 0 {
			valid = append(valid, r)
		}
	}
	if len(valid) == 0 {
		return nil
	}
	sort.Slice(valid, func(i, j int) bool {
		if valid[i].Start != valid[j].Start {
			return valid[i].Start < valid[j].Start
		}
		return valid[i].End < valid[j].End
	})
	merged := []byteRange{valid[0]}
	for _, r := range valid[1:] {
		last := &merged[len(merged)-1]
		if r.Start <= last.End {
			if r.End > last.End {
				last.End = r.End
			}
		} else {
			merged = append(merged, r)
		}
	}
	return merged
}

func rangeStats(ranges []byteRange) (uploadedBytes, contiguousOffset int64) {
	merged := mergeByteRanges(ranges)
	for _, r := range merged {
		uploadedBytes += r.End - r.Start
	}
	if len(merged) > 0 && merged[0].Start == 0 {
		contiguousOffset = merged[0].End
	}
	return uploadedBytes, contiguousOffset
}

func isCompleteRanges(ranges []byteRange, totalSize int64) bool {
	if totalSize == 0 {
		return true
	}
	merged := mergeByteRanges(ranges)
	return len(merged) == 1 && merged[0].Start == 0 && merged[0].End == totalSize
}

func clampChunkSize(requested, totalSize int64) int64 {
	size := requested
	if size <= 0 {
		switch {
		case totalSize < 64*1024*1024:
			size = 4 * 1024 * 1024
		case totalSize <= 512*1024*1024:
			size = defaultResumableChunkSize
		default:
			size = 16 * 1024 * 1024
		}
	}
	if size < minResumableChunkSize {
		size = minResumableChunkSize
	}
	if size > maxResumableChunkSize {
		size = maxResumableChunkSize
	}
	return size
}

type resumableSession struct {
	ID          string      `json:"id"`
	FileName    string      `json:"fileName"`
	Target      string      `json:"target"`
	Dir         string      `json:"dir"`
	TargetDir   string      `json:"targetDir"`
	Sender      string      `json:"sender"`
	Announce    bool        `json:"announce"`
	TotalSize   int64       `json:"totalSize"`
	ChunkSize   int64       `json:"chunkSize"`
	Fingerprint string      `json:"fingerprint"`
	Ranges      []byteRange `json:"ranges"`
	UpdatedAt   time.Time   `json:"updatedAt"`
	PartPath    string      `json:"partPath"`
	MetaPath    string      `json:"metaPath"`
	completed   bool
}

func (rs *resumableSession) snapshot() map[string]any {
	merged := mergeByteRanges(rs.Ranges)
	if merged == nil {
		merged = []byteRange{}
	}
	uploaded, contig := rangeStats(merged)
	return map[string]any{
		"uploadId":         rs.ID,
		"fileName":         rs.FileName,
		"totalSize":        rs.TotalSize,
		"chunkSize":        rs.ChunkSize,
		"ranges":           merged,
		"uploadedBytes":    uploaded,
		"contiguousOffset": contig,
		"updatedAt":        rs.UpdatedAt,
	}
}

type resumableManager struct {
	mu        sync.Mutex
	renameMu  sync.Mutex
	rootDir   string
	sessions  map[string]*resumableSession
	ttl       time.Duration
	nowFn     func() time.Time
	lastClean time.Time
}

func newResumableManager(rootDir string) *resumableManager {
	rm := &resumableManager{
		rootDir:  rootDir,
		sessions: make(map[string]*resumableSession),
		ttl:      resumableTTL,
		nowFn:    time.Now,
	}
	rm.scanAndCleanup(true)
	return rm
}

func (rm *resumableManager) now() time.Time {
	if rm.nowFn != nil {
		return rm.nowFn()
	}
	return time.Now()
}

func (rm *resumableManager) saveMetaLocked(rs *resumableSession) error {
	data, err := json.Marshal(rs)
	if err != nil {
		return err
	}
	dir := filepath.Dir(rs.MetaPath)
	tmp, err := os.CreateTemp(dir, ".lanbeam-meta-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, rs.MetaPath)
}

func (rm *resumableManager) removeSessionFiles(rs *resumableSession) {
	if rs == nil {
		return
	}
	if rs.PartPath != "" {
		_ = os.Remove(rs.PartPath)
	}
	if rs.MetaPath != "" {
		_ = os.Remove(rs.MetaPath)
	}
}

func (rm *resumableManager) scanAndCleanup(loadExisting bool) {
	if rm == nil || rm.rootDir == "" {
		return
	}
	now := rm.now()
	cutoff := now.Add(-rm.ttl)

	var expiredPaths []string
	var loaded []*resumableSession

	_ = filepath.WalkDir(rm.rootDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		name := d.Name()
		if d.IsDir() {
			if p != rm.rootDir && strings.EqualFold(name, MetaDirName) {
				return filepath.SkipDir
			}
			return nil
		}
		if !isInternalUploadTempName(name) {
			return nil
		}
		fi, infoErr := d.Info()
		if infoErr != nil {
			return nil
		}
		if strings.HasSuffix(strings.ToLower(name), resumableMetaSuffix) {
			raw, rErr := os.ReadFile(p)
			if rErr != nil {
				if fi.ModTime().Before(cutoff) {
					expiredPaths = append(expiredPaths, p)
				}
				return nil
			}
			var rs resumableSession
			if jErr := json.Unmarshal(raw, &rs); jErr != nil || rs.ID == "" || rs.PartPath == "" || rs.MetaPath == "" {
				if fi.ModTime().Before(cutoff) {
					expiredPaths = append(expiredPaths, p)
				}
				return nil
			}
			if !isWithinRoot(rm.rootDir, rs.PartPath) || !isWithinRoot(rm.rootDir, rs.MetaPath) {
				expiredPaths = append(expiredPaths, p)
				return nil
			}
			if rs.UpdatedAt.Before(cutoff) {
				expiredPaths = append(expiredPaths, rs.PartPath, rs.MetaPath)
				return nil
			}
			if _, statErr := os.Stat(rs.PartPath); statErr != nil {
				expiredPaths = append(expiredPaths, rs.MetaPath)
				return nil
			}
			if loadExisting {
				rs.Ranges = mergeByteRanges(rs.Ranges)
				loaded = append(loaded, &rs)
			}
			return nil
		}
		// Orphan .part files older than TTL
		if strings.HasSuffix(strings.ToLower(name), resumablePartSuffix) {
			if fi.ModTime().Before(cutoff) {
				metaCandidate := strings.TrimSuffix(p, resumablePartSuffix) + resumableMetaSuffix
				if _, mErr := os.Stat(metaCandidate); mErr != nil {
					expiredPaths = append(expiredPaths, p)
				}
			}
		}
		return nil
	})

	for _, ep := range expiredPaths {
		_ = os.Remove(ep)
	}

	rm.mu.Lock()
	defer rm.mu.Unlock()
	rm.lastClean = now
	for id, rs := range rm.sessions {
		if rs.UpdatedAt.Before(cutoff) {
			rm.removeSessionFiles(rs)
			delete(rm.sessions, id)
		}
	}
	if loadExisting {
		for _, rs := range loaded {
			if _, exists := rm.sessions[rs.ID]; !exists {
				rm.sessions[rs.ID] = rs
			}
		}
	}
}

func (rm *resumableManager) maybeCleanup() {
	rm.mu.Lock()
	should := rm.now().Sub(rm.lastClean) >= resumableCleanupInterval
	rm.mu.Unlock()
	if should {
		rm.scanAndCleanup(false)
	}
}

func (rm *resumableManager) getSession(id string) *resumableSession {
	rm.mu.Lock()
	defer rm.mu.Unlock()
	rs, ok := rm.sessions[id]
	if !ok || rs.completed {
		return nil
	}
	if rs.UpdatedAt.Before(rm.now().Add(-rm.ttl)) {
		rm.removeSessionFiles(rs)
		delete(rm.sessions, id)
		return nil
	}
	return rs
}

func newUploadID() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// finalizeUniqueRename atomically renames partPath into a non-existing file inside dir,
// appending " (n)" on collisions just like ReserveUniqueFile.
func (rm *resumableManager) finalizeUniqueRename(dir, filename, partPath string) (string, string, error) {
	safeName := sanitizeUploadFilename(filename)
	if err := SanitizeSegment(safeName); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", "", fmt.Errorf("create target directory: %w", err)
	}

	rm.renameMu.Lock()
	defer rm.renameMu.Unlock()

	stem, ext := splitNameExt(safeName)
	for i := 0; i < 10000; i++ {
		candidate := safeName
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		absPath := filepath.Join(dir, candidate)
		if _, err := os.Lstat(absPath); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", "", err
		}
		if err := os.Rename(partPath, absPath); err != nil {
			return "", "", err
		}
		return absPath, candidate, nil
	}
	return "", "", fmt.Errorf("unable to reserve unique filename for %q", filename)
}

func (s *Server) handleResumableInit(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	reqLang := resolveRequestLang(r, s.GetLanguage())
	var req struct {
		FileName    string `json:"fileName"`
		Size        int64  `json:"size"`
		ChunkSize   int64  `json:"chunkSize"`
		Fingerprint string `json:"fingerprint"`
		Target      string `json:"target"`
		Dir         string `json:"dir"`
		Sender      string `json:"sender"`
		Announce    *bool  `json:"announce"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	if req.Size < 0 {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.resumable.err.invalid_size"))
		return
	}
	target := strings.TrimSpace(req.Target)
	if target == "" {
		target = "stream"
	}
	if target != "stream" && target != "dir" {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.resumable.err.invalid_target"))
		return
	}
	if s.isDirBlockedForRequest(r) && target != "stream" {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	baseAbs, cleanDir, err := s.resolveUploadBase(target, req.Dir)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}

	rawName := strings.TrimSpace(req.FileName)
	if rawName == "" {
		rawName = "upload.bin"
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
					writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.resumable.err.path_escapes_root"))
					return
				}
			}
		}
	}
	safeName := sanitizeUploadFilename(targetName)
	if err := SanitizeSegment(safeName); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if isInternalUploadTempName(safeName) {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.resumable.err.reserved_filename"))
		return
	}
	sender := strings.TrimSpace(req.Sender)
	if sender == "" {
		sender = "Anonymous"
	}
	announce := target == "stream"
	if req.Announce != nil {
		announce = *req.Announce
	}
	fp := strings.TrimSpace(req.Fingerprint)
	if len(fp) > 256 {
		fp = fp[:256]
	}

	s.resumables.maybeCleanup()

	s.resumables.mu.Lock()
	// Resume matching unfinished session by targetDir + safeName + totalSize + fingerprint.
	if fp != "" {
		cutoff := s.resumables.now().Add(-s.resumables.ttl)
		for id, existing := range s.resumables.sessions {
			if existing.completed {
				continue
			}
			if existing.UpdatedAt.Before(cutoff) {
				s.resumables.removeSessionFiles(existing)
				delete(s.resumables.sessions, id)
				continue
			}
			if existing.TargetDir == targetDir && existing.FileName == safeName &&
				existing.TotalSize == req.Size && existing.Fingerprint == fp &&
				existing.Target == target {
				if _, statErr := os.Stat(existing.PartPath); statErr == nil {
					existing.Sender = sender
					existing.Announce = announce
					existing.UpdatedAt = s.resumables.now()
					_ = s.resumables.saveMetaLocked(existing)
					resp := existing.snapshot()
					resp["resumed"] = true
					s.resumables.mu.Unlock()
					writeJSON(w, http.StatusOK, resp)
					return
				}
				s.resumables.removeSessionFiles(existing)
				delete(s.resumables.sessions, id)
			}
		}
	}
	s.resumables.mu.Unlock()

	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	id, err := newUploadID()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	partPath := filepath.Join(targetDir, resumableFilePrefix+id+resumablePartSuffix)
	metaPath := filepath.Join(targetDir, resumableFilePrefix+id+resumableMetaSuffix)
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_RDWR|os.O_EXCL, 0o644)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = f.Close()

	rs := &resumableSession{
		ID:          id,
		FileName:    safeName,
		Target:      target,
		Dir:         cleanDir,
		TargetDir:   targetDir,
		Sender:      sender,
		Announce:    announce,
		TotalSize:   req.Size,
		ChunkSize:   clampChunkSize(req.ChunkSize, req.Size),
		Fingerprint: fp,
		Ranges:      []byteRange{},
		UpdatedAt:   s.resumables.now(),
		PartPath:    partPath,
		MetaPath:    metaPath,
	}

	s.resumables.mu.Lock()
	if err := s.resumables.saveMetaLocked(rs); err != nil {
		s.resumables.mu.Unlock()
		_ = os.Remove(partPath)
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.resumables.sessions[id] = rs
	resp := rs.snapshot()
	resp["resumed"] = false
	s.resumables.mu.Unlock()

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleResumableStatus(w http.ResponseWriter, r *http.Request) {
	reqLang := resolveRequestLang(r, s.GetLanguage())
	id := strings.TrimSpace(r.PathValue("id"))
	rs := s.resumables.getSession(id)
	if rs == nil {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.resumable.err.session_not_found"))
		return
	}
	if s.isDirBlockedForRequest(r) && rs.Target != "stream" {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}
	s.resumables.mu.Lock()
	resp := rs.snapshot()
	s.resumables.mu.Unlock()
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleResumableChunk(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	reqLang := resolveRequestLang(r, s.GetLanguage())
	id := strings.TrimSpace(r.PathValue("id"))
	rs := s.resumables.getSession(id)
	if rs == nil {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.resumable.err.session_not_found"))
		return
	}
	if s.isDirBlockedForRequest(r) && rs.Target != "stream" {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}

	offsetStr := strings.TrimSpace(r.URL.Query().Get("offset"))
	offset, err := strconv.ParseInt(offsetStr, 10, 64)
	if err != nil || offset < 0 || offset > rs.TotalSize {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.resumable.err.invalid_offset"))
		return
	}

	f, err := os.OpenFile(rs.PartPath, os.O_WRONLY, 0o644)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.resumable.err.part_missing"))
			return
		}
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}

	bp := streamBufPool.Get().(*[]byte)
	buf := *bp
	var written int64
	cur := offset
	maxRemain := rs.TotalSize - offset
	var copyErr error

	for {
		toRead := len(buf)
		if int64(toRead) > maxRemain+1 {
			toRead = int(maxRemain + 1)
		}
		if toRead <= 0 {
			toRead = 1
		}
		n, readErr := r.Body.Read(buf[:toRead])
		if n > 0 {
			if written+int64(n) > maxRemain {
				copyErr = errors.New(i18n.T(reqLang, "server.resumable.err.chunk_exceeds_size"))
				break
			}
			nw, writeErr := f.WriteAt(buf[:n], cur)
			written += int64(nw)
			cur += int64(nw)
			if writeErr != nil {
				copyErr = writeErr
				break
			}
			if nw != n {
				copyErr = io.ErrShortWrite
				break
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			copyErr = readErr
			break
		}
	}
	streamBufPool.Put(bp)
	closeErr := f.Close()

	if copyErr != nil || closeErr != nil || r.Context().Err() != nil {
		// Preserve .part and previously committed ranges so the client can resume safely.
		msg := i18n.T(reqLang, "server.resumable.err.chunk_interrupted")
		if copyErr != nil {
			msg = copyErr.Error()
		} else if closeErr != nil {
			msg = closeErr.Error()
		}
		writeJSONError(w, http.StatusBadRequest, msg)
		return
	}

	s.resumables.mu.Lock()
	if rs.completed {
		s.resumables.mu.Unlock()
		writeJSONError(w, http.StatusConflict, i18n.T(reqLang, "server.resumable.err.already_completed"))
		return
	}
	if written > 0 {
		rs.Ranges = mergeByteRanges(append(rs.Ranges, byteRange{Start: offset, End: offset + written}))
	}
	rs.UpdatedAt = s.resumables.now()
	if saveErr := s.resumables.saveMetaLocked(rs); saveErr != nil {
		s.resumables.mu.Unlock()
		writeJSONError(w, http.StatusInternalServerError, saveErr.Error())
		return
	}
	resp := rs.snapshot()
	resp["chunkOffset"] = offset
	resp["chunkBytes"] = written
	s.resumables.mu.Unlock()

	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleResumableComplete(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	reqLang := resolveRequestLang(r, s.GetLanguage())
	id := strings.TrimSpace(r.PathValue("id"))
	rs := s.resumables.getSession(id)
	if rs == nil {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.resumable.err.session_not_found"))
		return
	}
	if s.isDirBlockedForRequest(r) && rs.Target != "stream" {
		writeJSONErrorCode(w, http.StatusServiceUnavailable, "DIR_PAUSED", errDirPausedMsg)
		return
	}

	s.resumables.mu.Lock()
	if rs.completed {
		s.resumables.mu.Unlock()
		writeJSONError(w, http.StatusConflict, i18n.T(reqLang, "server.resumable.err.already_completed"))
		return
	}
	if !isCompleteRanges(rs.Ranges, rs.TotalSize) {
		resp := rs.snapshot()
		resp["error"] = i18n.T(reqLang, "server.resumable.err.incomplete")
		s.resumables.mu.Unlock()
		writeJSON(w, http.StatusConflict, resp)
		return
	}
	rs.completed = true
	partPath := rs.PartPath
	metaPath := rs.MetaPath
	targetDir := rs.TargetDir
	fileName := rs.FileName
	totalSize := rs.TotalSize
	target := rs.Target
	sender := rs.Sender
	announce := rs.Announce
	s.resumables.mu.Unlock()

	var sniffed string
	if totalSize > 0 {
		pf, oErr := os.Open(partPath)
		if oErr != nil {
			s.resumables.mu.Lock()
			rs.completed = false
			s.resumables.mu.Unlock()
			writeJSONError(w, http.StatusInternalServerError, oErr.Error())
			return
		}
		sniff := make([]byte, 512)
		n, _ := io.ReadFull(pf, sniff)
		_ = pf.Close()
		if n > 0 {
			sniffed = http.DetectContentType(sniff[:n])
		}
	}

	absPath, finalName, err := s.resumables.finalizeUniqueRename(targetDir, fileName, partPath)
	if err != nil {
		s.resumables.mu.Lock()
		rs.completed = false
		s.resumables.mu.Unlock()
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = os.Remove(metaPath)

	s.resumables.mu.Lock()
	delete(s.resumables.sessions, id)
	s.resumables.mu.Unlock()

	mimeType := refineMimeType(finalName, sniffed)
	att := Attachment{
		Name:     finalName,
		RelPath:  s.relToRoot(absPath),
		Size:     totalSize,
		MimeType: mimeType,
		IsDir:    false,
		Kind:     ClassifyFile(finalName, mimeType, false),
	}

	var createdMsg *Message
	if target == "stream" && announce {
		if sender == "" {
			sender = "Anonymous"
		}
		m, addErr := s.store.Add(Message{
			Type:        "file",
			Sender:      sender,
			SenderIP:    clientIP(r),
			ClientID:    s.senderClientID(r),
			Attachments: []Attachment{att},
		})
		if addErr != nil {
			writeJSONError(w, http.StatusInternalServerError, addErr.Error())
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

func (s *Server) handleResumableDelete(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	s.resumables.mu.Lock()
	rs, ok := s.resumables.sessions[id]
	if ok {
		s.resumables.removeSessionFiles(rs)
		delete(s.resumables.sessions, id)
	}
	s.resumables.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"deleted": ok, "uploadId": id})
}
