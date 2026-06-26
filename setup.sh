#!/usr/bin/env bash
# Interactive setup for the OpenProject MCP server config.
# Creates ~/.config/openproject-mcp/config.json (or $OPENPROJECT_MCP_CONFIG).
set -euo pipefail

CONFIG_PATH="${OPENPROJECT_MCP_CONFIG:-$HOME/.config/openproject-mcp/config.json}"

echo "OpenProject MCP — instance setup"
echo "Config file: $CONFIG_PATH"
echo

read -r -p "Instance name (e.g. work): " NAME
read -r -p "OpenProject base URL (e.g. https://op.example.com): " HOST
read -r -s -p "API token (My Account → Access tokens → API): " APIKEY
echo
read -r -p "Skip TLS verification? [y/N]: " INSECURE_ANS

INSECURE=false
case "$INSECURE_ANS" in
	[yY]*) INSECURE=true ;;
esac

mkdir -p "$(dirname "$CONFIG_PATH")"
chmod 700 "$(dirname "$CONFIG_PATH")"

# Merge into existing config if present, otherwise create fresh. Uses the token
# via an env var so it never appears in the process list / shell history.
export OP_NAME="$NAME" OP_HOST="$HOST" OP_APIKEY="$APIKEY" OP_INSECURE="$INSECURE"

python3 - "$CONFIG_PATH" <<'PY'
import json, os, sys

path = sys.argv[1]
try:
    with open(path) as f:
        cfg = json.load(f)
except FileNotFoundError:
    cfg = {"default_instance": "", "instances": {}}
cfg.setdefault("instances", {})
name = os.environ["OP_NAME"]
cfg["instances"][name] = {
    "host": os.environ["OP_HOST"].rstrip("/"),
    "apikey": os.environ["OP_APIKEY"],
    "insecure": os.environ["OP_INSECURE"] == "true",
}
if not cfg.get("default_instance"):
    cfg["default_instance"] = name

with open(path, "w") as f:
    json.dump(cfg, f, indent=2)
os.chmod(path, 0o600)
print(f"Saved instance '{name}' to {path}")
PY

echo
echo "Done. Start the server with:  ./openproject-mcp"
echo "Or via Docker:  docker run -p 8080:8080 -v \$(dirname \"$CONFIG_PATH\"):/data openproject-mcp"
