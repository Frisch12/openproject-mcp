package projects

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

const projectsAPI = "/projects"

type service struct {
	reg *openproject.Registry
}

func (s *service) list(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var filters []openproject.Filter
	if q := req.GetString("query", ""); q != "" {
		filters = append(filters, openproject.Filter{Name: "name_and_identifier", Operator: "~", Values: []string{q}})
	}
	if req.GetBool("active_only", false) {
		filters = append(filters, openproject.Filter{Name: "active", Operator: "=", Values: []string{"t"}})
	}

	query, err := openproject.CollectionQuery(filters, map[string]string{
		"pageSize": optools.PageParam(req, "pageSize", 50),
		"offset":   optools.PageParam(req, "offset", 1),
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	data, status, err := op.DoJSON("GET", projectsAPI+query, nil)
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
		var p map[string]any
		json.Unmarshal(el, &p)
		compact = append(compact, map[string]any{
			"id":         p["id"],
			"name":       p["name"],
			"identifier": p["identifier"],
			"active":     p["active"],
			"public":     p["public"],
		})
	}
	return optools.JSONResult(map[string]any{"total": total, "projects": compact}), nil
}

func (s *service) get(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	id := req.GetString("id", "")
	data, status, err := op.DoJSON("GET", projectsAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status == http.StatusNotFound {
		return mcp.NewToolResultError(fmt.Sprintf("Project %s not found", id)), nil
	}
	if status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return optools.RawResult(data), nil
}

func (s *service) create(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	body := map[string]any{"name": req.GetString("name", "")}
	if v := req.GetString("identifier", ""); v != "" {
		body["identifier"] = v
	}
	if v := req.GetString("description", ""); v != "" {
		body["description"] = map[string]string{"raw": v}
	}
	links := map[string]any{}
	if v := req.GetString("parent_id", ""); v != "" {
		links["parent"] = map[string]string{"href": projectHref(v)}
	}
	if len(links) > 0 {
		body["_links"] = links
	}

	data, status, err := op.DoJSON("POST", projectsAPI, body)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return optools.RawResult(data), nil
}

func (s *service) update(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	id := req.GetString("id", "")
	body := map[string]any{}
	if v := req.GetString("name", ""); v != "" {
		body["name"] = v
	}
	if v := req.GetString("description", ""); v != "" {
		body["description"] = map[string]string{"raw": v}
	}
	if v, ok := req.GetArguments()["active"].(bool); ok {
		body["active"] = v
	}
	if len(body) == 0 {
		return mcp.NewToolResultError("nothing to update: provide at least one of name, description, active"), nil
	}

	bodyData, _ := json.Marshal(body)
	headers := map[string]string{"Content-Type": "application/json"}
	data, status, err := op.DoRaw("PATCH", projectsAPI+"/"+id, bodyData, headers)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return optools.RawResult(data), nil
}

func (s *service) remove(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	id := req.GetString("id", "")

	// Safety net: without confirm=true, describe the target instead of deleting.
	if !req.GetBool("confirm", false) {
		name := id
		if data, status, _ := op.DoJSON("GET", projectsAPI+"/"+id, nil); status == http.StatusOK {
			var p map[string]any
			json.Unmarshal(data, &p)
			if n, ok := p["name"].(string); ok {
				name = fmt.Sprintf("%q (id %s)", n, id)
			}
		}
		return mcp.NewToolResultError(fmt.Sprintf(
			"Refusing to delete project %s without confirmation. Deleting a project removes all its work packages permanently. Re-call op_projects_delete with confirm=true to proceed.", name)), nil
	}

	data, status, err := op.DoJSON("DELETE", projectsAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusNoContent && status != http.StatusOK && status != http.StatusAccepted {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Project %s deleted", id)), nil
}

// Tools returns the project management tools.
func Tools(reg *openproject.Registry) []server.ServerTool {
	s := &service{reg: reg}
	ip := optools.InstanceParam()

	return []server.ServerTool{
		{
			Tool: mcp.NewTool("op_projects_list",
				mcp.WithDescription("List projects, optionally filtered by name/identifier"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("query", mcp.Description("Filter by name or identifier (substring)")),
				mcp.WithBoolean("active_only", mcp.Description("Only active projects")),
				mcp.WithNumber("pageSize", mcp.Description("Results per page (default 50)")),
				mcp.WithNumber("offset", mcp.Description("Page number, 1-based (default 1)")),
				ip,
			),
			Handler: s.list,
		},
		{
			Tool: mcp.NewTool("op_projects_get",
				mcp.WithDescription("Get a project by ID or identifier"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Project ID or identifier"), mcp.Required()),
				ip,
			),
			Handler: s.get,
		},
		{
			Tool: mcp.NewTool("op_projects_create",
				mcp.WithDescription("Create a new project"),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("name", mcp.Description("Project name"), mcp.Required()),
				mcp.WithString("identifier", mcp.Description("URL identifier (lowercase, no spaces); auto-generated if omitted")),
				mcp.WithString("description", mcp.Description("Project description (markdown)")),
				mcp.WithString("parent_id", mcp.Description("Parent project ID for a subproject")),
				ip,
			),
			Handler: s.create,
		},
		{
			Tool: mcp.NewTool("op_projects_update",
				mcp.WithDescription("Update a project's name, description or active state"),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Project ID or identifier"), mcp.Required()),
				mcp.WithString("name", mcp.Description("New name")),
				mcp.WithString("description", mcp.Description("New description (markdown)")),
				mcp.WithBoolean("active", mcp.Description("Active state (false archives the project)")),
				ip,
			),
			Handler: s.update,
		},
		{
			Tool: mcp.NewTool("op_projects_delete",
				mcp.WithDescription("Delete a project permanently (requires confirm=true). Removes all its work packages."),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(true),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Project ID or identifier"), mcp.Required()),
				mcp.WithBoolean("confirm", mcp.Description("Must be true to actually delete")),
				ip,
			),
			Handler: s.remove,
		},
	}
}

// projectHref builds the API href for a project link.
func projectHref(id string) string { return "/api/v3/projects/" + id }
