# openproject-mcp

MCP server for OpenProject, in Go. Multi-instance, Docker (`scratch`). Ported
from the `nextcloud-mcp-go` architecture. Talks to the OpenProject REST API v3
(HAL+JSON).

## Stack

- Go 1.26, single direct dependency `github.com/mark3labs/mcp-go` v0.55.1.
- Transport: Streamable HTTP (`POST /mcp`), `GET /health`. Default port 8080
  (`--port` flag or `PORT` env).
- Auth: HTTP Basic, user `apikey` + API token, per instance.

## Conventions

- **Domain packages** under `internal/`, no technical layers. `main.go` in root
  (single binary, no `cmd/`).
- `internal/openproject/` = infrastructure (config, client, registry).
- `internal/optools/` = shared MCP result/param helpers.
- Each domain exports `Tools(*openproject.Registry) []server.ServerTool`; a
  private `service` struct holds the registry; handlers are methods on it.
- Handler signature: `func(ctx, mcp.CallToolRequest) (*mcp.CallToolResult, error)`.
- Errors returned as `mcp.NewToolResultError(msg), nil` (never a transport error).
- Every tool has an optional `instance` param (`optools.InstanceParam()`) and the
  three hint annotations (ReadOnly/Destructive/OpenWorld).
- Tool names are prefixed `op_`.
- Tools are registered **eagerly** in `main.go` (no lazy session loading).

## OpenProject API notes

- Base path `/api/v3`; the client prepends it — pass paths like `/work_packages`.
- List endpoints are HAL collections: unwrap with `openproject.UnwrapCollection`.
- Filters: `openproject.Filter` + `CollectionQuery` build the `filters=[{…}]`
  JSON query param. Operators: `=`, `~` (contains), `**` (full-text), `o` (open).
- Work package create/update use `_links` hrefs (`/api/v3/types/1` etc.) and a
  `description.raw` formattable. Updates need `lockVersion` — `op_wp_update`
  fetches it automatically.
- Hours for time entries are ISO-8601 durations (`isoDuration` converts 1.5 →
  `PT1H30M`).

## Security

- Credentials stored clear-text in `config.json`; written `0600` (dir `0700`).
- `config.json`, the built binary and `.env` are gitignored — never commit.
- Delete tools require `confirm=true` (safety net).

## Build / test

```bash
go build -ldflags="-s -w" -o openproject-mcp .
go test ./...        # config, registry, filter encoding
go vet ./...
docker build -t openproject-mcp .
```

## State

- Status: initial implementation complete. 24 tools across 5 domains + config.
- Verified: build, vet, unit tests, MCP handshake + tools/list + tool-call error
  paths (Python smoke client). **Not yet** verified live against a real
  OpenProject instance (needs host + API token).

## Next steps / open items

- Live test against a real instance (`op_config_add_instance` → `op_projects_list`
  → `op_wp_create`/`op_wp_update`).
- Consider: attachments, queries/saved views, project memberships, work package
  relations — not yet implemented.
