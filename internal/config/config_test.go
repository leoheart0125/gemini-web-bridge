package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureTokenFileCreatesWith0600AndReuses(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "nested", "token")

	tok1, err := EnsureTokenFile(tokenPath)
	if err != nil {
		t.Fatalf("EnsureTokenFile create failed: %v", err)
	}
	if len(tok1) != TokenByteLen*2 {
		t.Fatalf("expected %d hex chars, got %d", TokenByteLen*2, len(tok1))
	}

	info, err := os.Stat(tokenPath)
	if err != nil {
		t.Fatalf("stat token file: %v", err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", perm)
	}

	tok2, err := EnsureTokenFile(tokenPath)
	if err != nil {
		t.Fatalf("EnsureTokenFile reload failed: %v", err)
	}
	if tok1 != tok2 {
		t.Fatalf("expected stable token on reload, got %q vs %q", tok1, tok2)
	}
}

func TestLoadEnvAndFlagOverrides(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")

	t.Setenv("BRIDGE_ADDR", "127.0.0.1:19999")
	t.Setenv("BRIDGE_TOKEN_FILE", tokenPath)
	t.Setenv("BRIDGE_EXTENSION_IDS", "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa,chrome-extension://bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb")

	cfg, err := Load(nil)
	if err != nil {
		t.Fatalf("Load from env failed: %v", err)
	}
	if cfg.Addr != "127.0.0.1:19999" {
		t.Fatalf("unexpected addr: %q", cfg.Addr)
	}
	if cfg.TokenFile != tokenPath {
		t.Fatalf("unexpected token file: %q", cfg.TokenFile)
	}
	patterns := cfg.AllowedOriginPatterns()
	if len(patterns) != 2 ||
		patterns[0] != "chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa" ||
		patterns[1] != "chrome-extension://bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb" {
		t.Fatalf("unexpected origin patterns: %#v", patterns)
	}

	cfgFlag, err := Load([]string{"-addr", "127.0.0.1:20001", "-extension-ids", "cccccccccccccccccccccccccccccccc"})
	if err != nil {
		t.Fatalf("Load with flags failed: %v", err)
	}
	if cfgFlag.Addr != "127.0.0.1:20001" {
		t.Fatalf("flag did not override addr: %q", cfgFlag.Addr)
	}
	if got := cfgFlag.AllowedOriginPatterns(); len(got) != 1 || got[0] != "chrome-extension://cccccccccccccccccccccccccccccccc" {
		t.Fatalf("flag did not override extension IDs: %#v", got)
	}
}

func TestLoadDefaultExtensionID(t *testing.T) {
	dir := t.TempDir()
	tokenPath := filepath.Join(dir, "token")

	cfg, err := Load([]string{"-token-file", tokenPath})
	if err != nil {
		t.Fatalf("Load defaults failed: %v", err)
	}
	if cfg.Addr != DefaultAddr {
		t.Fatalf("expected default addr %q, got %q", DefaultAddr, cfg.Addr)
	}
	patterns := cfg.AllowedOriginPatterns()
	if len(patterns) != 1 || patterns[0] != "chrome-extension://"+DefaultExtensionID {
		t.Fatalf("unexpected default patterns: %#v", patterns)
	}
}
