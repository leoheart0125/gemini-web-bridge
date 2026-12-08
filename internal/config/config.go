package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	// DefaultAddr is the default loopback listen address for the bridge daemon.
	DefaultAddr = "127.0.0.1:18765"

	// DefaultExtensionID is the fixed Chrome Extension ID derived from the dev RSA key in extension/manifest.json.
	DefaultExtensionID = "edfnmfpemiaopbhjdbdldgbemkojnbmi"

	// TokenByteLen is the number of random bytes generated for the shared bridge token.
	TokenByteLen = 32
)

// Config holds runtime configuration for the Gemini Web Bridge daemon.
type Config struct {
	Addr         string
	TokenFile    string
	Token        string
	ExtensionIDs []string
}

// DefaultTokenFile returns ~/.config/gemini-web-bridge/token.
func DefaultTokenFile() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve user home dir: %w", err)
	}
	return filepath.Join(home, ".config", "gemini-web-bridge", "token"), nil
}

// Load parses configuration from defaults, environment variables, and CLI flags,
// and ensures the bridge token file exists (auto-generating one with 0600 permissions if missing).
func Load(args []string) (*Config, error) {
	defaultTokenFile, err := DefaultTokenFile()
	if err != nil {
		return nil, err
	}

	addrDefault := DefaultAddr
	if v := strings.TrimSpace(os.Getenv("BRIDGE_ADDR")); v != "" {
		addrDefault = v
	}

	tokenFileDefault := defaultTokenFile
	if v := strings.TrimSpace(os.Getenv("BRIDGE_TOKEN_FILE")); v != "" {
		tokenFileDefault = v
	}

	extIDsDefault := DefaultExtensionID
	if v := strings.TrimSpace(os.Getenv("BRIDGE_EXTENSION_IDS")); v != "" {
		extIDsDefault = v
	}

	fs := flag.NewFlagSet("gemini-web-bridge", flag.ContinueOnError)
	addr := fs.String("addr", addrDefault, "HTTP/WebSocket listen address (env: BRIDGE_ADDR)")
	tokenFile := fs.String("token-file", tokenFileDefault, "Path to shared bridge token file (env: BRIDGE_TOKEN_FILE)")
	extIDsRaw := fs.String("extension-ids", extIDsDefault, "Comma-separated allowed Chrome Extension IDs (env: BRIDGE_EXTENSION_IDS)")

	if err := fs.Parse(args); err != nil {
		return nil, err
	}

	resolvedAddr := strings.TrimSpace(*addr)
	if resolvedAddr == "" {
		return nil, errors.New("listen address must not be empty")
	}

	resolvedTokenFile := strings.TrimSpace(*tokenFile)
	if resolvedTokenFile == "" {
		return nil, errors.New("token file path must not be empty")
	}

	token, err := EnsureTokenFile(resolvedTokenFile)
	if err != nil {
		return nil, err
	}

	extIDs := parseExtensionIDs(*extIDsRaw)
	if len(extIDs) == 0 {
		return nil, errors.New("at least one allowed extension ID must be configured")
	}

	return &Config{
		Addr:         resolvedAddr,
		TokenFile:    resolvedTokenFile,
		Token:        token,
		ExtensionIDs: extIDs,
	}, nil
}

// EnsureTokenFile reads the token at path, or creates a new 32-byte random hex token with 0600 permissions if missing.
func EnsureTokenFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err == nil {
		token := strings.TrimSpace(string(data))
		if token == "" {
			return "", fmt.Errorf("token file %q exists but is empty", path)
		}
		return token, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read token file %q: %w", path, err)
	}

	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create token directory %q: %w", dir, err)
	}

	raw := make([]byte, TokenByteLen)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate random token: %w", err)
	}
	token := hex.EncodeToString(raw)

	if err := os.WriteFile(path, []byte(token+"\n"), 0o600); err != nil {
		return "", fmt.Errorf("write token file %q: %w", path, err)
	}
	return token, nil
}

// AllowedOriginPatterns returns WebSocket OriginPatterns matching chrome-extension://<id>.
func (c *Config) AllowedOriginPatterns() []string {
	patterns := make([]string, 0, len(c.ExtensionIDs))
	for _, id := range c.ExtensionIDs {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		if strings.Contains(id, "://") {
			patterns = append(patterns, id)
		} else {
			patterns = append(patterns, "chrome-extension://"+id)
		}
	}
	return patterns
}

func parseExtensionIDs(raw string) []string {
	parts := strings.Split(raw, ",")
	seen := make(map[string]struct{}, len(parts))
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		id := strings.TrimSpace(p)
		id = strings.TrimPrefix(id, "chrome-extension://")
		id = strings.TrimSuffix(id, "/")
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}
