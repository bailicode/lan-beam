package share

import (
	"errors"
	"fmt"
	"mime"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// MetaDirName stores optional metadata (e.g. persisted message history).
const MetaDirName = ".lanbeam"

var windowsReservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true,
	"COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true,
	"LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

var textExtensions = map[string]bool{
	".txt": true, ".md": true, ".markdown": true, ".json": true, ".jsonc": true,
	".yaml": true, ".yml": true, ".toml": true, ".xml": true, ".csv": true,
	".tsv": true, ".log": true, ".ini": true, ".conf": true, ".cfg": true,
	".env": true, ".properties": true, ".gitignore": true, ".gitattributes": true,
	".go": true, ".mod": true, ".sum": true, ".js": true, ".mjs": true,
	".cjs": true, ".ts": true, ".tsx": true, ".jsx": true, ".py": true,
	".rb": true, ".rs": true, ".java": true, ".kt": true, ".kts": true,
	".scala": true, ".c": true, ".h": true, ".cpp": true, ".cc": true,
	".cxx": true, ".hpp": true, ".cs": true, ".php": true, ".swift": true,
	".sql": true, ".sh": true, ".bash": true, ".zsh": true, ".fish": true,
	".bat": true, ".cmd": true, ".ps1": true, ".css": true, ".scss": true,
	".sass": true, ".less": true, ".html": true, ".htm": true, ".xhtml": true,
	".svg": true, ".vue": true, ".svelte": true, ".astro": true, ".graphql": true,
	".proto": true, ".makefile": true, ".dockerfile": true, ".tf": true,
	".hcl": true, ".lua": true, ".r": true, ".diff": true, ".patch": true,
}

var textBasenames = map[string]bool{
	"makefile": true, "dockerfile": true, "readme": true, "license": true,
	"changelog": true, "jenkinsfile": true, "vagrantfile": true, ".gitignore": true,
	".env": true, ".editorconfig": true,
}

var archiveExtensions = map[string]bool{
	".zip": true, ".tar": true, ".gz": true, ".tgz": true, ".bz2": true,
	".xz": true, ".zst": true, ".7z": true, ".rar": true, ".iso": true,
}

var alreadyCompressedExtensions = map[string]bool{
	".zip": true, ".gz": true, ".tgz": true, ".7z": true, ".rar": true,
	".bz2": true, ".xz": true, ".zst": true, ".jpg": true, ".jpeg": true,
	".png": true, ".webp": true, ".gif": true, ".heic": true, ".avif": true,
	".mp4": true, ".mkv": true, ".mov": true, ".webm": true, ".avi": true,
	".mp3": true, ".aac": true, ".flac": true, ".ogg": true, ".m4a": true,
	".pdf": true, ".apk": true, ".ipa": true, ".dmg": true, ".pkg": true,
	".exe": true, ".msi": true, ".iso": true, ".deb": true, ".rpm": true,
}

var imageExtensions = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true,
	".bmp": true, ".ico": true, ".avif": true, ".heic": true, ".heif": true,
	".tiff": true, ".tif": true, ".svg": true,
}

var videoExtensions = map[string]bool{
	".mp4": true, ".webm": true, ".mov": true, ".mkv": true, ".avi": true,
	".m4v": true, ".ogv": true, ".flv": true, ".wmv": true,
}

var audioExtensions = map[string]bool{
	".mp3": true, ".wav": true, ".ogg": true, ".m4a": true, ".flac": true,
	".aac": true, ".opus": true, ".wma": true,
}

// SanitizeSegment validates a single file or directory name segment for cross-platform safety.
func SanitizeSegment(seg string) error {
	if seg == "" || seg == "." || seg == ".." {
		return fmt.Errorf("invalid path segment %q", seg)
	}
	if strings.HasSuffix(seg, ".") || strings.HasSuffix(seg, " ") {
		return fmt.Errorf("path segment %q cannot end with dot or space", seg)
	}
	for _, r := range seg {
		if r < 0x20 || r == '/' || r == '\\' || strings.ContainsRune("<>:\"|?*", r) {
			return fmt.Errorf("path segment %q contains invalid character", seg)
		}
	}
	stem := seg
	if idx := strings.IndexByte(stem, '.'); idx >= 0 {
		stem = stem[:idx]
	}
	if windowsReservedNames[strings.ToUpper(stem)] {
		return fmt.Errorf("path segment %q uses a reserved device name", seg)
	}
	return nil
}

// ValidateRelPath normalizes a slash-separated relative path and rejects traversal or reserved segments.
func ValidateRelPath(rel string) (string, error) {
	if strings.ContainsRune(rel, '\x00') {
		return "", errors.New("path contains null byte")
	}
	norm := strings.ReplaceAll(rel, "\\", "/")
	// Reject Windows drive letter prefixes like C:/foo
	if len(norm) >= 2 && norm[1] == ':' && ((norm[0] >= 'A' && norm[0] <= 'Z') || (norm[0] >= 'a' && norm[0] <= 'z')) {
		return "", fmt.Errorf("absolute path %q is not allowed", rel)
	}
	norm = strings.Trim(norm, "/")
	if norm == "" {
		return "", nil
	}
	parts := strings.Split(norm, "/")
	cleanParts := make([]string, 0, len(parts))
	for i, part := range parts {
		if part == "" {
			continue
		}
		if err := SanitizeSegment(part); err != nil {
			return "", err
		}
		if i == 0 && strings.EqualFold(part, MetaDirName) {
			return "", fmt.Errorf("access to %s is forbidden", MetaDirName)
		}
		cleanParts = append(cleanParts, part)
	}
	if len(cleanParts) > 0 && strings.EqualFold(cleanParts[0], MetaDirName) {
		return "", fmt.Errorf("access to %s is forbidden", MetaDirName)
	}
	return strings.Join(cleanParts, "/"), nil
}

// canonicalPath resolves symlinks (and Windows 8.3 short names such as
// RUNNER~1 -> runneradmin) for the deepest existing ancestor of p, preserving
// any remaining path components. This keeps symlink-escape checks accurate even
// when callers pass an unexpanded root path.
func canonicalPath(p string) string {
	probe := p
	var tail []string
	for {
		if eval, err := filepath.EvalSymlinks(probe); err == nil {
			for i := len(tail) - 1; i >= 0; i-- {
				eval = filepath.Join(eval, tail[i])
			}
			return eval
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		tail = append(tail, filepath.Base(probe))
		probe = parent
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

func isWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(canonicalPath(root), canonicalPath(candidate))
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return true
}

// SafeResolve resolves rel inside root, rejecting path traversal and symlink escapes.
func SafeResolve(root, rel string) (absPath, cleanRel string, err error) {
	cleanRel, err = ValidateRelPath(rel)
	if err != nil {
		return "", "", err
	}
	if cleanRel == "" {
		return root, "", nil
	}
	absPath = filepath.Join(root, filepath.FromSlash(cleanRel))
	if !isWithinRoot(root, absPath) {
		return "", "", fmt.Errorf("path %q escapes shared root", rel)
	}

	// Verify deepest existing ancestor does not resolve outside root via symlinks.
	probe := absPath
	for {
		if _, statErr := os.Lstat(probe); statErr == nil {
			evalProbe, evalErr := filepath.EvalSymlinks(probe)
			if evalErr != nil {
				return "", "", fmt.Errorf("resolve symlink for %q: %w", rel, evalErr)
			}
			if !isWithinRoot(root, evalProbe) {
				return "", "", fmt.Errorf("symlink %q escapes shared root", rel)
			}
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			break
		}
		probe = parent
	}
	return absPath, cleanRel, nil
}

// sanitizeUploadFilename cleans a client-provided filename into a safe single segment.
func sanitizeUploadFilename(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if idx := strings.LastIndexByte(name, '/'); idx >= 0 {
		name = name[idx+1:]
	}
	name = strings.TrimSpace(name)
	var b strings.Builder
	for _, r := range name {
		if r < 0x20 || strings.ContainsRune("<>:\"|?*/\\", r) {
			b.WriteByte('_')
		} else {
			b.WriteRune(r)
		}
	}
	cleaned := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if cleaned == "" || cleaned == "." || cleaned == ".." {
		return "file"
	}
	stem := cleaned
	if idx := strings.IndexByte(stem, '.'); idx >= 0 {
		stem = stem[:idx]
	}
	if windowsReservedNames[strings.ToUpper(stem)] {
		cleaned = "_" + cleaned
	}
	return cleaned
}

func splitNameExt(filename string) (stem, ext string) {
	ext = filepath.Ext(filename)
	// Keep dotfiles like ".env" intact as stem without splitting into empty stem
	if ext == filename {
		return filename, ""
	}
	return strings.TrimSuffix(filename, ext), ext
}

// ReserveUniqueFile atomically creates a new non-existing file inside dir, appending " (n)" on collisions.
func ReserveUniqueFile(dir, filename string) (*os.File, string, string, error) {
	safeName := sanitizeUploadFilename(filename)
	if err := SanitizeSegment(safeName); err != nil {
		return nil, "", "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", "", fmt.Errorf("create target directory: %w", err)
	}
	stem, ext := splitNameExt(safeName)
	for i := 0; i < 10000; i++ {
		candidate := safeName
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
		}
		absPath := filepath.Join(dir, candidate)
		f, err := os.OpenFile(absPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err == nil {
			return f, absPath, candidate, nil
		}
		if !os.IsExist(err) {
			return nil, "", "", err
		}
	}
	return nil, "", "", fmt.Errorf("unable to reserve unique filename for %q", filename)
}

// ReserveUniqueDir atomically creates a unique directory inside parent, appending " (n)" on collisions.
func ReserveUniqueDir(parent, dirname string) (absPath, finalName string, err error) {
	safeName := sanitizeUploadFilename(dirname)
	if err := SanitizeSegment(safeName); err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", "", fmt.Errorf("create parent directory: %w", err)
	}
	for i := 0; i < 10000; i++ {
		candidate := safeName
		if i > 0 {
			candidate = fmt.Sprintf("%s (%d)", safeName, i)
		}
		absPath = filepath.Join(parent, candidate)
		err = os.Mkdir(absPath, 0o755)
		if err == nil {
			return absPath, candidate, nil
		}
		if !os.IsExist(err) {
			return "", "", err
		}
	}
	return "", "", fmt.Errorf("unable to reserve unique directory for %q", dirname)
}

// GuessMimeType resolves a MIME type from extension with fallback.
func GuessMimeType(name string) string {
	ext := strings.ToLower(filepath.Ext(name))
	if ext != "" {
		if m := mime.TypeByExtension(ext); m != "" {
			return m
		}
	}
	switch ext {
	case ".md", ".markdown":
		return "text/markdown; charset=utf-8"
	case ".go", ".rs", ".py", ".ts", ".tsx", ".jsx", ".sh", ".bat", ".ps1", ".yaml", ".yml", ".toml", ".log", ".ini", ".conf", ".sql":
		return "text/plain; charset=utf-8"
	case ".apk":
		return "application/vnd.android.package-archive"
	case ".dmg":
		return "application/x-apple-diskimage"
	case ".exe", ".msi":
		return "application/octet-stream"
	case ".7z":
		return "application/x-7z-compressed"
	case ".rar":
		return "application/vnd.rar"
	case ".webp":
		return "image/webp"
	case ".mkv":
		return "video/x-matroska"
	}
	return "application/octet-stream"
}

// ClassifyFile returns a UI category string for a file entry.
func ClassifyFile(name, mimeType string, isDir bool) string {
	if isDir {
		return "folder"
	}
	lowerName := strings.ToLower(name)
	ext := strings.ToLower(filepath.Ext(name))
	if imageExtensions[ext] || strings.HasPrefix(mimeType, "image/") {
		return "image"
	}
	if videoExtensions[ext] || strings.HasPrefix(mimeType, "video/") {
		return "video"
	}
	if audioExtensions[ext] || strings.HasPrefix(mimeType, "audio/") {
		return "audio"
	}
	if ext == ".pdf" || mimeType == "application/pdf" {
		return "pdf"
	}
	if archiveExtensions[ext] {
		return "archive"
	}
	if textExtensions[ext] || textBasenames[lowerName] || strings.HasPrefix(mimeType, "text/") || mimeType == "application/json" {
		return "text"
	}
	return "file"
}

// IsAlreadyCompressed reports whether zip.Store is preferable to zip.Deflate.
func IsAlreadyCompressed(name string) bool {
	return alreadyCompressedExtensions[strings.ToLower(filepath.Ext(name))]
}

// FormatContentDisposition formats an RFC 5987 Content-Disposition header supporting Unicode filenames.
func FormatContentDisposition(filename string, inline bool) string {
	disposition := "attachment"
	if inline {
		disposition = "inline"
	}
	var ascii strings.Builder
	for _, r := range filename {
		if r >= 0x20 && r <= 0x7e && r != '"' && r != '\\' && r != ';' {
			ascii.WriteRune(r)
		} else {
			ascii.WriteByte('_')
		}
	}
	fallback := ascii.String()
	if fallback == "" {
		fallback = "download"
	}
	encoded := url.PathEscape(filename)
	return fmt.Sprintf(`%s; filename="%s"; filename*=UTF-8''%s`, disposition, fallback, encoded)
}
