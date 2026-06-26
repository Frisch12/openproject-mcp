package users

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

const usersAPI = "/users"

type service struct {
	reg *openproject.Registry
}

func (s *service) list(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var filters []openproject.Filter
	if v := req.GetString("query", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "name", Operator: "~", Values: []string{v}})
	}

	query, err := openproject.CollectionQuery(filters, map[string]string{
		"pageSize": optools.PageParam(req, "pageSize", 50),
		"offset":   optools.PageParam(req, "offset", 1),
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	data, status, err := op.DoJSON("GET", usersAPI+query, nil)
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
		var u map[string]any
		json.Unmarshal(el, &u)
		compact = append(compact, map[string]any{
			"id":     u["id"],
			"name":   u["name"],
			"login":  u["login"],
			"email":  u["email"],
			"status": u["status"],
		})
	}
	return optools.JSONResult(map[string]any{"total": total, "users": compact}), nil
}

func (s *service) get(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return s.fetch(req, req.GetString("id", ""))
}

func (s *service) me(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return s.fetch(req, "me")
}

func (s *service) fetch(req mcp.CallToolRequest, id string) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	data, status, err := op.DoJSON("GET", usersAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status == http.StatusNotFound {
		return mcp.NewToolResultError(fmt.Sprintf("User %s not found", id)), nil
	}
	if status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return optools.RawResult(data), nil
}

// Tools returns the user tools.
func Tools(reg *openproject.Registry) []server.ServerTool {
	s := &service{reg: reg}
	ip := optools.InstanceParam()

	return []server.ServerTool{
		{
			Tool: mcp.NewTool("op_users_list",
				mcp.WithDescription("List users (requires admin rights), optionally filtered by name"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("query", mcp.Description("Filter by name (substring)")),
				mcp.WithNumber("pageSize", mcp.Description("Results per page (default 50)")),
				mcp.WithNumber("offset", mcp.Description("Page number, 1-based (default 1)")),
				ip,
			),
			Handler: s.list,
		},
		{
			Tool: mcp.NewTool("op_users_get",
				mcp.WithDescription("Get a user by ID"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("User ID"), mcp.Required()),
				ip,
			),
			Handler: s.get,
		},
		{
			Tool: mcp.NewTool("op_users_me",
				mcp.WithDescription("Get the currently authenticated user (the API key owner)"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				ip,
			),
			Handler: s.me,
		},
	}
}
