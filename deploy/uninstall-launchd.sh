#!/usr/bin/env bash
set -euo pipefail

PLIST_DEST="$HOME/Library/LaunchAgents/local.gemini-web-bridge.plist"

launchctl bootout "gui/$(id -u)" "$PLIST_DEST" 2>/dev/null || true
rm -f "$PLIST_DEST"

echo "Uninstalled local.gemini-web-bridge launchd service ($PLIST_DEST)."
echo "Note: ~/.local/bin/gemini-web-bridge and ~/.config/gemini-web-bridge are preserved."
echo "Delete them manually if you want a complete cleanup."
