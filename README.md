# OpenProject MCP Server

A [Model Context Protocol](https://modelcontextprotocol.io) server for
[OpenProject](https://www.openproject.org), written in Go. It exposes projects,
work packages, users, time tracking and metadata of one or more OpenProject
instances to MCP-capable clients (Claude, etc.) over Streamable HTTP.

It mirrors the architecture of the sibling
[`nextcloud-mcp-go`](../nextcloud-mcp-go) server: a thin, dependency-light Go
binary with a multi-instance registry, runtime instance management, and a
`scratch`-based Docker image.

## Features

- **Multiple instances** — configure any number of OpenProject servers; every
  tool takes an optional `instance` parameter (omit it to use the default).
- **Runtime configuration** — add/remove/select instances via MCP tools, no
  restart needed.
- **Full CRUD** for projects and work packages, with a confirmation safety net
  on every destructive (delete) operation.
- **Automatic optimistic locking** — work package updates fetch the current
  `lockVersion` for you.
- **HAL+JSON aware** — list endpoints are unwrapped (`_embedded.elements`,
  `total`) and filters are encoded into OpenProject's JSON filter format.

## Tools

| Group | Tools |
|-------|-------|
| Config | `op_config_add_instance`, `op_config_remove_instance`, `op_config_list_instances`, `op_config_set_default` |
| Projects | `op_projects_list`, `op_projects_get`, `op_projects_create`, `op_projects_update`, `op_projects_delete` |
| Work packages | `op_wp_list`, `op_wp_get`, `op_wp_create`, `op_wp_update`, `op_wp_add_comment`, `op_wp_delete` |
| Users | `op_users_list`, `op_users_get`, `op_users_me` |
| Time tracking | `op_time_list`, `op_time_create`, `op_time_delete` |
| Metadata | `op_meta_statuses`, `op_meta_types`, `op_meta_priorities` |

Destructive tools (`*_delete`) require `confirm=true`. Called without it, they
return a description of the target and refuse to act.

## Setup

### 1. Get an API token

In OpenProject: **My Account → Access tokens → API → Generate**. The server
authenticates via HTTP Basic Auth using the username `apikey` and this token.

### 2. Configure an instance

Interactive:

```bash
./setup.sh
```

Or write the config manually to `~/.config/openproject-mcp/config.json`
(`OPENPROJECT_MCP_CONFIG` overrides the path):

```json
{
  "default_instance": "work",
  "instances": {
    "work": {
      "host": "https://op.example.com",
      "apikey": "your-api-token",
      "insecure": false
    }
  }
}
```

> Credentials are stored in clear text. The file is written with `0600`
> permissions (dir `0700`); those permissions are the security boundary — keep
> the file off shared volumes and out of version control.

### 3. Run

Build and run locally:

```bash
go build -ldflags="-s -w" -o openproject-mcp .
./openproject-mcp                 # listens on 0.0.0.0:8080
./openproject-mcp --port 9000     # or set PORT=9000
```

Endpoints:

- `POST /mcp` — MCP Streamable HTTP endpoint
- `GET /health` — `{"status":"ok"}`

### Docker

```bash
docker build -t openproject-mcp .
docker run -p 8080:8080 \
  -v ~/.config/openproject-mcp:/data \
  openproject-mcp
```

The image is built `FROM scratch` (~8 MB). Inside the container the config lives
at `/data/config.json` (`OPENPROJECT_MCP_CONFIG` is preset).

## Architecture

```
main.go                       # server init, config tools, eager tool registration
internal/
├── openproject/              # infrastructure
│   ├── config.go             # InstanceConfig, Config, load/save
│   ├── client.go             # per-instance HTTP client, HAL helpers, filters
│   └── registry.go           # thread-safe instance pool
├── optools/                  # shared MCP result/param helpers
├── projects/                 # op_projects_* tools
├── workpackages/             # op_wp_* tools
├── users/                    # op_users_* tools
├── timeentries/              # op_time_* tools
└── meta/                     # op_meta_* tools (read-only enumerations)
```

See [`docs/dev/architecture.md`](docs/dev/architecture.md) for the multi-instance
flow, HAL handling and design decisions.

## Stack

| Component | Version |
|-----------|---------|
| Go | 1.26 |
| [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go) | v0.55.1 |
| OpenProject API | v3 (tested compatible: 14–17.x) |
| Docker base | `scratch` |

## Development

```bash
go test ./...     # unit tests (config, registry, filter encoding)
go vet ./...
```
