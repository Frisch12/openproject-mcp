package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"openproject-mcp/internal/meta"
	"openproject-mcp/internal/openproject"
	"openproject-mcp/internal/projects"
	"openproject-mcp/internal/timeentries"
	"openproject-mcp/internal/users"
	"openproject-mcp/internal/workpackages"
)

func main() {
	port := 8080
	for i := 1; i < len(os.Args); i++ {
		switch os.Args[i] {
		case "--port":
			if i+1 < len(os.Args) {
				if p, err := strconv.Atoi(os.Args[i+1]); err == nil {
					port = p
				}
				i++
			}
		}
	}
	if p := os.Getenv("PORT"); p != "" {
		if v, err := strconv.Atoi(p); err == nil {
			port = v
		}
	}

	configPath := openproject.DefaultConfigPath()
	cfg, err := openproject.LoadConfig(configPath)
	if err != nil {
		log.Fatalf("Failed to load config from %s: %v", configPath, err)
	}

	reg := openproject.NewRegistry(configPath, cfg)

	srv := server.NewMCPServer("openproject", "1.0.0",
		server.WithToolCapabilities(true),
	)

	registerConfigTools(srv, reg)
	// All domain tools are registered eagerly. With ~24 tools the flat list is
	// manageable, and it keeps the server stateless (no per-session tool scoping).
	srv.AddTools(projects.Tools(reg)...)
	srv.AddTools(workpackages.Tools(reg)...)
	srv.AddTools(users.Tools(reg)...)
	srv.AddTools(timeentries.Tools(reg)...)
	srv.AddTools(meta.Tools(reg)...)

	mcpHTTP := server.NewStreamableHTTPServer(srv,
		server.WithEndpointPath("/mcp"),
	)

	mux := http.NewServeMux()
	mux.Handle("/mcp", mcpHTTP)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
	})

	addr := fmt.Sprintf("0.0.0.0:%d", port)
	log.Printf("OpenProject MCP server listening on http://%s", addr)
	log.Printf("  MCP endpoint: POST http://%s/mcp", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

func registerConfigTools(srv *server.MCPServer, reg *openproject.Registry) {
	srv.AddTool(
		mcp.NewTool("op_config_add_instance",
			mcp.WithDescription("Add or update an OpenProject instance"),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString("name", mcp.Description("Instance name"), mcp.Required()),
			mcp.WithString("host", mcp.Description("OpenProject base URL (e.g. https://op.example.com)"), mcp.Required()),
			mcp.WithString("apikey", mcp.Description("API token (from My Account → Access tokens)"), mcp.Required()),
			mcp.WithBoolean("insecure", mcp.Description("Skip TLS verification")),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.GetString("name", "")
			inst := openproject.InstanceConfig{
				Host:   req.GetString("host", ""),
				APIKey: req.GetString("apikey", ""),
			}
			if v, ok := req.GetArguments()["insecure"].(bool); ok {
				inst.Insecure = v
			}
			if err := reg.AddInstance(name, inst); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf("Instance %q added (host: %s)", name, inst.Host)), nil
		},
	)

	srv.AddTool(
		mcp.NewTool("op_config_remove_instance",
			mcp.WithDescription("Remove an OpenProject instance"),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(true),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString("name", mcp.Description("Instance name"), mcp.Required()),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.GetString("name", "")
			if err := reg.RemoveInstance(name); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf("Instance %q removed", name)), nil
		},
	)

	srv.AddTool(
		mcp.NewTool("op_config_list_instances",
			mcp.WithDescription("List configured instances (* = default)"),
			mcp.WithReadOnlyHintAnnotation(true),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithOpenWorldHintAnnotation(false),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(reg.ListInstances()), nil
		},
	)

	srv.AddTool(
		mcp.NewTool("op_config_set_default",
			mcp.WithDescription("Set the default instance"),
			mcp.WithReadOnlyHintAnnotation(false),
			mcp.WithDestructiveHintAnnotation(false),
			mcp.WithOpenWorldHintAnnotation(false),
			mcp.WithString("name", mcp.Description("Instance name"), mcp.Required()),
		),
		func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			name := req.GetString("name", "")
			if err := reg.SetDefault(name); err != nil {
				return mcp.NewToolResultError(err.Error()), nil
			}
			return mcp.NewToolResultText(fmt.Sprintf("Default instance set to %q", name)), nil
		},
	)
}
