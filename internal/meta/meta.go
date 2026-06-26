// Package meta exposes read-only OpenProject enumeration endpoints
// (statuses, types, priorities) used to resolve IDs for work package operations.
package meta

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"openproject-mcp/internal/openproject"
	"openproject-mcp/internal/optools"
)

type service struct {
	reg *openproject.Registry
}

// listEnum fetches a global enumeration collection and compacts id/name.
func (s *service) listEnum(req mcp.CallToolRequest, path string) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	data, status, err := op.DoJSON("GET", path, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}

	elements, total, err := openproject.UnwrapCollection(data)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	compact := make([]map[string]any, 0, len(elements))
	for _, el := range elements {
		var e map[string]any
		json.Unmarshal(el, &e)
		item := map[string]any{"id": e["id"], "name": e["name"]}
		if v, ok := e["isClosed"]; ok {
			item["isClosed"] = v
		}
		if v, ok := e["color"]; ok {
			item["color"] = v
		}
		compact = append(compact, item)
	}
	return optools.JSONResult(map[string]any{"total": total, "items": compact}), nil
}

// Tools returns the metadata lookup tools.
func Tools(reg *openproject.Registry) []server.ServerTool {
	s := &service{reg: reg}
	ip := optools.InstanceParam()

	enum := func(name, desc, path string) server.ServerTool {
		return server.ServerTool{
			Tool: mcp.NewTool(name,
				mcp.WithDescription(desc),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				ip,
			),
			Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return s.listEnum(req, path)
			},
		}
	}

	return []server.ServerTool{
		enum("op_meta_statuses", "List all work package statuses (id, name, isClosed)", "/statuses"),
		enum("op_meta_types", "List all work package types (id, name, color)", "/types"),
		enum("op_meta_priorities", "List all work package priorities (id, name)", "/priorities"),
	}
}
