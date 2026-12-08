#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BIN_SRC="$ROOT_DIR/bin/gemini-web-bridge"
PLIST_SRC="$ROOT_DIR/deploy/local.gemini-web-bridge.plist"
PLIST_DEST="$HOME/Library/LaunchAgents/local.gemini-web-bridge.plist"
INSTALL_BIN="$HOME/.local/bin/gemini-web-bridge"

if [[ ! -f "$BIN_SRC" ]]; then
  echo "Error: binary not found at $BIN_SRC (run 'make build' or download release archive first)." >&2
  exit 1
fi

if [[ ! -f "$PLIST_SRC" ]]; then
  echo "Error: plist template not found at $PLIST_SRC." >&2
  exit 1
fi

xattr -dr com.apple.quarantine "$BIN_SRC" 2>/dev/null || true

mkdir -p "$HOME/.local/bin" "$HOME/.config/gemini-web-bridge" "$HOME/Library/LaunchAgents"

cp "$BIN_SRC" "$INSTALL_BIN"
chmod +x "$INSTALL_BIN"

sed -e "s|__HOME__|$HOME|g" "$PLIST_SRC" > "$PLIST_DEST"

launchctl bootout "gui/$(id -u)" "$PLIST_DEST" 2>/dev/null || true
launchctl bootstrap "gui/$(id -u)" "$PLIST_DEST"

echo "Installed and started local.gemini-web-bridge -> $PLIST_DEST"
echo "Shared Token path: ~/.config/gemini-web-bridge/token"
echo "Run 'cat ~/.config/gemini-web-bridge/token' to view your Shared Token."
