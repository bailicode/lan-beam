package share

import (
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestValidateRelPathAndTraversal(t *testing.T) {
	valid := map[string]string{
		"":                "",
		"/":               "",
		"docs/readme.md":  "docs/readme.md",
		`docs\sub\a.txt`:  "docs/sub/a.txt",
		"中文目录/测试文件.exe":   "中文目录/测试文件.exe",
		".env":            ".env",
		"folder/file.tar": "folder/file.tar",
	}
	for input, want := range valid {
		got, err := ValidateRelPath(input)
		if err != nil {
			t.Errorf("ValidateRelPath(%q) unexpected error: %v", input, err)
		}
		if got != want {
			t.Errorf("ValidateRelPath(%q) = %q, want %q", input, got, want)
		}
	}

	invalid := []string{
		"../secret.txt",
		`..\secret.txt`,
		"a/../../secret.txt",
		"a/b/..",
		"a/./b",
		"foo\x00bar",
		`C:\Windows\System32`,
		"C:/Windows",
		".lanbeam",
		".lanbeam/history.json",
		"CON",
		"dir/nul.txt",
		"com1",
		"lpt9.log",
		"bad:name.txt",
		"bad*name.txt",
		"trailingspace ",
		"trailingdot.",
	}
	for _, input := range invalid {
		if got, err := ValidateRelPath(input); err == nil {
			t.Errorf("ValidateRelPath(%q) expected error, got %q", input, got)
		}
	}
}

func TestSafeResolveSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()

	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	linkPath := filepath.Join(root, "escape")
	if err := os.Symlink(outside, linkPath); err != nil {
		if runtime.GOOS == "windows" {
			t.Skipf("symlink creation unavailable without privileges on Windows: %v", err)
		}
		t.Fatal(err)
	}

	if _, _, err := SafeResolve(root, "escape/secret.txt"); err == nil {
		t.Fatal("expected SafeResolve to reject symlink escaping shared root")
	}
	if _, _, err := SafeResolve(root, "escape/newfile.txt"); err == nil {
		t.Fatal("expected SafeResolve to reject new file under escaping symlink")
	}
}

func TestReserveUniqueFileConcurrent(t *testing.T) {
	dir := t.TempDir()
	const count = 20
	var wg sync.WaitGroup
	names := make(chan string, count)
	errs := make(chan error, count)

	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f, _, finalName, err := ReserveUniqueFile(dir, "photo.png")
			if err != nil {
				errs <- err
				return
			}
			_, _ = f.WriteString(finalName)
			_ = f.Close()
			names <- finalName
		}()
	}
	wg.Wait()
	close(names)
	close(errs)

	for err := range errs {
		t.Fatalf("ReserveUniqueFile failed: %v", err)
	}
	seen := make(map[string]bool)
	for name := range names {
		if seen[name] {
			t.Fatalf("duplicate reserved filename: %s", name)
		}
		seen[name] = true
	}
	if len(seen) != count {
		t.Fatalf("got %d unique files, want %d", len(seen), count)
	}
	if !seen["photo.png"] {
		t.Fatalf("expected original filename photo.png to be used first")
	}
}

func TestReserveUniqueDir(t *testing.T) {
	dir := t.TempDir()
	_, n1, err := ReserveUniqueDir(dir, "assets")
	if err != nil {
		t.Fatal(err)
	}
	_, n2, err := ReserveUniqueDir(dir, "assets")
	if err != nil {
		t.Fatal(err)
	}
	_, n3, err := ReserveUniqueDir(dir, "assets")
	if err != nil {
		t.Fatal(err)
	}
	if n1 != "assets" || n2 != "assets (1)" || n3 != "assets (2)" {
		t.Fatalf("unexpected unique dir names: %q, %q, %q", n1, n2, n3)
	}
}

func TestFormatContentDisposition(t *testing.T) {
	cd := FormatContentDisposition("软件安装包 v1.0.exe", false)
	if cd == "" || cd[:11] != "attachment;" {
		t.Fatalf("unexpected disposition: %s", cd)
	}
	inline := FormatContentDisposition("pic.png", true)
	if inline[:7] != "inline;" {
		t.Fatalf("unexpected inline disposition: %s", inline)
	}
}
