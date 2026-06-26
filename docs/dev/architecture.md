# Architecture

The OpenProject MCP server is a single Go binary that bridges MCP clients to one
or more OpenProject instances via the OpenProject REST API v3 (HAL+JSON). It is a
direct port of the `nextcloud-mcp-go` architecture, adapted to OpenProject's
authentication and HAL response format.

## System overview

```
┌────────────┐   MCP / Streamable HTTP   ┌──────────────────────┐   REST v3 / HAL+JSON   ┌──────────────┐
│ MCP client │ ────────────────────────► │  openproject-mcp     │ ─────────────────────► │ OpenProject  │
│ (Claude…)  │ ◄──────────────────────── │  (this server)       │ ◄───────────────────── │ instance(s)  │
└────────────┘     POST /mcp, /health     └──────────────────────┘   Basic auth (apikey)  └──────────────┘
```

## Components

### `internal/openproject` — infrastructure

- **`config.go`** — `InstanceConfig{Host, APIKey, Insecure}` and `Config`
  (`default_instance` + named `instances`). Loaded from
  `OPENPROJECT_MCP_CONFIG` or `~/.config/openproject-mcp/config.json`. Saved with
  dir `0700` / file `0600`.
- **`client.go`** — one `*Client` per instance. Every request goes to
  `<host>/api/v3<path>` with HTTP Basic Auth (`apikey:<token>`).
  - `DoJSON` / `DoRaw` — request helpers.
  - `Filter` + `EncodeFilters` / `CollectionQuery` — build OpenProject's
    `filters=[{...}]` JSON query parameter plus pagination/sort.
  - `Collection` + `UnwrapCollection` — unwrap the HAL list envelope
    (`_embedded.elements`, `total`).
- **`registry.go`** — thread-safe (`sync.RWMutex`) pool mapping instance name →
  client. `GetClient("")` resolves the default. Mutations persist immediately.

### `internal/optools` — shared helpers

MCP result formatting (`JSONResult`, `RawResult`), the shared optional
`instance` parameter (`InstanceParam`), and positive-integer pagination parsing
(`PageParam`).

### Domain packages

Each of `projects`, `workpackages`, `users`, `timeentries`, `meta` follows the
same shape:

```go
type service struct { reg *openproject.Registry }
func (s *service) handler(ctx, req) (*mcp.CallToolResult, error) { … }
func Tools(reg *openproject.Registry) []server.ServerTool { … }
```

`main.go` registers config tools, then eagerly registers every domain's
`Tools(reg)`.

## Request flow (a tool call)

```
tools/call op_wp_list {project_id: "3", status_id: "1"}
        │
        ▼
workpackages.service.list
        │  reg.GetClient(req.GetString("instance",""))   → default instance client
        │  build []Filter → openproject.CollectionQuery   → ?filters=[…]&pageSize=…
        │  client.DoJSON("GET", "/work_packages?…")        → Basic auth, /api/v3 root
        │  openproject.UnwrapCollection(body)              → elements, total
        ▼
mcp.NewToolResultText(compact JSON)
```

## Multi-instance model

```
config.json ──load──► Config ──► Registry { "work": *Client, "home": *Client }
                                     ▲                    │
            op_config_add_instance ──┘   every tool ──────┘ GetClient(instance|default)
            (writes config.json,
             updates pool live)
```

Every tool exposes an optional `instance` string. Empty → `DefaultInstance`.
Unknown → error listing available instances. The four `op_config_*` tools manage
the pool at runtime and persist changes to disk on every mutation.

## Key design decisions

- **HTTP Basic auth with `apikey`** — OpenProject's documented API-key scheme
  (`apikey:<token>`). One `*Client` per instance caches the credentials.
- **Eager tool registration (no lazy loading)** — the sibling Nextcloud server
  lazy-loads tools per session to keep its ~76-tool list small. With only ~24
  tools here, eager global registration is simpler and keeps the server free of
  per-session tool scoping. (On mcp-go v0.55.1 a global loader stub also cannot
  hide itself via `DeleteSessionTools`, so lazy self-removal would be leaky.)
- **Automatic `lockVersion`** — `op_wp_update` GETs the work package to read the
  current `lockVersion` before PATCHing, so callers never manage optimistic-lock
  versions. A `409 Conflict` is surfaced as a retry hint.
- **Delete safety net** — `*_delete` tools require `confirm=true`. Without it they
  fetch and echo the target's name/subject and refuse, giving the model an
  explicit confirmation step that works with any MCP client (independent of
  client-side elicitation support).
- **Errors as tool results** — handlers return `mcp.NewToolResultError(msg), nil`
  rather than a transport error, so the model sees and can react to the message.
- **Minimal dependencies** — only `mark3labs/mcp-go`; everything else is stdlib.

## Transport

Streamable HTTP via `server.NewStreamableHTTPServer` on `POST /mcp`, plus a
plain `GET /health`. The mcp-go streamable server issues an `Mcp-Session-Id` on
`initialize`; clients echo it on subsequent requests.
