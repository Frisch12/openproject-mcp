#!/usr/bin/env bash
# Register the OpenProject MCP server with Claude.
#
# By default it registers the running HTTP server with the Claude Code CLI.
# Use --desktop to additionally wire it into Claude Desktop via the mcp-remote
# stdio bridge (Desktop cannot speak Streamable HTTP directly).
#
# Usage:
#   ./configure-claude.sh [--name NAME] [--url URL | --port PORT]
#                         [--scope local|user|project] [--desktop] [--remove]
set -euo pipefail

NAME="openproject"
URL=""
PORT="8080"
SCOPE="local"
DESKTOP=false
REMOVE=false

while [ $# -gt 0 ]; do
	case "$1" in
		--name) NAME="$2"; shift 2 ;;
		--url) URL="$2"; shift 2 ;;
		--port) PORT="$2"; shift 2 ;;
		--scope) SCOPE="$2"; shift 2 ;;
		--desktop) DESKTOP=true; shift ;;
		--remove) REMOVE=true; shift ;;
		-h|--help)
			grep '^#' "$0" | sed 's/^# \{0,1\}//'; exit 0 ;;
		*) echo "Unknown option: $1" >&2; exit 1 ;;
	esac
done

[ -z "$URL" ] && URL="http://localhost:${PORT}/mcp"
HEALTH_URL="${URL%/mcp}/health"

# ── Claude Code CLI ──────────────────────────────────────────────────────────
if ! command -v claude >/dev/null 2>&1; then
	echo "error: 'claude' CLI not found in PATH." >&2
	exit 1
fi

# Remove the named server from every scope. Claude resolves local > project >
# user, so a leftover entry in another scope would silently shadow a new one —
# purge all of them to keep exactly one registration.
purge_all_scopes() {
	local removed=""
	local s
	for s in local project user; do
		if claude mcp remove "$NAME" --scope "$s" >/dev/null 2>&1; then
			removed="$removed $s"
		fi
	done
	[ -n "$removed" ] && echo "  cleared existing '$NAME' from scope(s):$removed"
	return 0
}

if [ "$REMOVE" = true ]; then
	purge_all_scopes
	echo "Removed MCP server '$NAME' from Claude Code (all scopes)."
	exit 0
fi

# Pre-flight: is the server reachable? (warn only, don't block)
if command -v curl >/dev/null 2>&1; then
	if curl -fsS --max-time 3 "$HEALTH_URL" >/dev/null 2>&1; then
		echo "✓ Server reachable at $HEALTH_URL"
	else
		echo "⚠ Server not reachable at $HEALTH_URL — start it first (./openproject-mcp or docker run)."
		echo "  Registering anyway; Claude will connect once the server is up."
	fi
fi

# Idempotent: purge any existing entry in ALL scopes, then add fresh in the
# requested one. This prevents a stale entry in another scope from shadowing it.
purge_all_scopes
claude mcp add --transport http --scope "$SCOPE" "$NAME" "$URL"
echo "✓ Registered '$NAME' → $URL with Claude Code (scope: $SCOPE)."
echo "  Verify:  claude mcp get $NAME"

# ── Claude Desktop (optional) ────────────────────────────────────────────────
if [ "$DESKTOP" = true ]; then
	DESKTOP_CFG="$HOME/Library/Application Support/Claude/claude_desktop_config.json"
	echo
	echo "Configuring Claude Desktop ($DESKTOP_CFG)…"
	mkdir -p "$(dirname "$DESKTOP_CFG")"
	[ -f "$DESKTOP_CFG" ] || echo '{}' > "$DESKTOP_CFG"

	NAME="$NAME" URL="$URL" python3 - "$DESKTOP_CFG" <<'PY'
import json, os, sys
path = sys.argv[1]
try:
    with open(path) as f:
        cfg = json.load(f)
except (FileNotFoundError, json.JSONDecodeError):
    cfg = {}
cfg.setdefault("mcpServers", {})
# Desktop is stdio-only, so bridge to the HTTP server via mcp-remote.
cfg["mcpServers"][os.environ["NAME"]] = {
    "command": "npx",
    "args": ["-y", "mcp-remote", os.environ["URL"]],
}
with open(path, "w") as f:
    json.dump(cfg, f, indent=2)
print(f"✓ Added '{os.environ['NAME']}' to Claude Desktop (via npx mcp-remote).")
PY
	echo "  Restart Claude Desktop to load it. Requires Node.js/npx in PATH."
fi
