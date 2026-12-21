package main

import (
	"bytes"
	"testing"
)

func TestParseCLIArgsDefaults(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.opts.RootDir != "." {
		t.Fatalf("RootDir = %q, want .", cfg.opts.RootDir)
	}
	if cfg.opts.Port != 7000 {
		t.Fatalf("Port = %d, want 7000", cfg.opts.Port)
	}
	if cfg.opts.Host != "0.0.0.0" {
		t.Fatalf("Host = %q, want 0.0.0.0", cfg.opts.Host)
	}
	if cfg.opts.InboxDir != "received" {
		t.Fatalf("InboxDir = %q, want received", cfg.opts.InboxDir)
	}
}

func TestParseCLIArgsFlagsAfterPositional(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"./docs", "-p", "7005", "--readonly", "--pin", "1234", "-d"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.opts.RootDir != "./docs" || cfg.opts.Port != 7005 || !cfg.opts.ReadOnly || cfg.opts.PIN != "1234" || !cfg.opts.Debug {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestParseCLIArgsFlagsBeforePositional(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"--port=7009", "--allow-firewall", "--no-qr", "./docs"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.opts.RootDir != "./docs" || cfg.opts.Port != 7009 || !cfg.allowFirewall || !cfg.opts.NoQR {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestParseCLIArgsVersionAndMultipleDirs(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"-v"}, &buf)
	if err != nil || !cfg.showVersion {
		t.Fatalf("expected showVersion=true, got %+v err=%v", cfg, err)
	}
	if _, err := parseCLIArgs([]string{"dir1", "dir2"}, &buf); err == nil {
		t.Fatal("expected error when passing more than one directory")
	}
}
