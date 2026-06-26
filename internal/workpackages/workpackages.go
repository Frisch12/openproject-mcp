package workpackages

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

const wpAPI = "/work_packages"

type service struct {
	reg *openproject.Registry
}

func (s *service) list(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var filters []openproject.Filter
	if v := req.GetString("project_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "project", Operator: "=", Values: []string{v}})
	}
	if v := req.GetString("status_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "status", Operator: "=", Values: []string{v}})
	}
	if v := req.GetString("type_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "type", Operator: "=", Values: []string{v}})
	}
	if v := req.GetString("assignee_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "assignee", Operator: "=", Values: []string{v}})
	}
	if v := req.GetString("query", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "search", Operator: "**", Values: []string{v}})
	}
	if req.GetBool("open_only", false) {
		filters = append(filters, openproject.Filter{Name: "status", Operator: "o", Values: []string{}})
	}

	query, err := openproject.CollectionQuery(filters, map[string]string{
		"pageSize": optools.PageParam(req, "pageSize", 50),
		"offset":   optools.PageParam(req, "offset", 1),
		"sortBy":   req.GetString("sort_by", ""),
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	data, status, err := op.DoJSON("GET", wpAPI+query, nil)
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
		var wp map[string]any
		json.Unmarshal(el, &wp)
		compact = append(compact, map[string]any{
			"id":          wp["id"],
			"subject":     wp["subject"],
			"type":        linkTitle(wp, "type"),
			"status":      linkTitle(wp, "status"),
			"priority":    linkTitle(wp, "priority"),
			"assignee":    linkTitle(wp, "assignee"),
			"project":     linkTitle(wp, "project"),
			"lockVersion": wp["lockVersion"],
		})
	}
	return optools.JSONResult(map[string]any{"total": total, "work_packages": compact}), nil
}

func (s *service) get(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	id := req.GetString("id", "")
	data, status, err := op.DoJSON("GET", wpAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status == http.StatusNotFound {
		return mcp.NewToolResultError(fmt.Sprintf("Work package %s not found", id)), nil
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

	projectID := req.GetString("project_id", "")
	typeID := req.GetString("type_id", "")

	body := map[string]any{"subject": req.GetString("subject", "")}
	if v := req.GetString("description", ""); v != "" {
		body["description"] = map[string]string{"raw": v}
	}
	links := map[string]any{
		"project": href("/api/v3/projects/", projectID),
		"type":    href("/api/v3/types/", typeID),
	}
	if v := req.GetString("status_id", ""); v != "" {
		links["status"] = href("/api/v3/statuses/", v)
	}
	if v := req.GetString("assignee_id", ""); v != "" {
		links["assignee"] = href("/api/v3/users/", v)
	}
	if v := req.GetString("priority_id", ""); v != "" {
		links["priority"] = href("/api/v3/priorities/", v)
	}
	if v := req.GetString("parent_id", ""); v != "" {
		links["parent"] = href("/api/v3/work_packages/", v)
	}
	body["_links"] = links

	// Creating in a project context lets OpenProject resolve project-specific defaults.
	data, status, err := op.DoJSON("POST", "/projects/"+projectID+"/work_packages", body)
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

	// Auto-fetch the current lockVersion so the caller need not manage it.
	getData, status, err := op.DoJSON("GET", wpAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d fetching work package %s: %s", status, id, string(getData))), nil
	}
	var current map[string]any
	json.Unmarshal(getData, &current)

	body := map[string]any{"lockVersion": current["lockVersion"]}
	if v := req.GetString("subject", ""); v != "" {
		body["subject"] = v
	}
	if v := req.GetString("description", ""); v != "" {
		body["description"] = map[string]string{"raw": v}
	}
	links := map[string]any{}
	if v := req.GetString("status_id", ""); v != "" {
		links["status"] = href("/api/v3/statuses/", v)
	}
	if v := req.GetString("type_id", ""); v != "" {
		links["type"] = href("/api/v3/types/", v)
	}
	if v := req.GetString("assignee_id", ""); v != "" {
		links["assignee"] = href("/api/v3/users/", v)
	}
	if v := req.GetString("priority_id", ""); v != "" {
		links["priority"] = href("/api/v3/priorities/", v)
	}
	if len(links) > 0 {
		body["_links"] = links
	}
	if len(body) == 1 { // only lockVersion present
		return mcp.NewToolResultError("nothing to update: provide subject, description, status_id, type_id, assignee_id or priority_id"), nil
	}

	bodyData, _ := json.Marshal(body)
	headers := map[string]string{"Content-Type": "application/json"}
	data, status, err := op.DoRaw("PATCH", wpAPI+"/"+id, bodyData, headers)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status == http.StatusConflict {
		return mcp.NewToolResultError("conflict: the work package was modified concurrently. Retry to fetch the latest version."), nil
	}
	if status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return optools.RawResult(data), nil
}

func (s *service) addComment(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	id := req.GetString("id", "")
	body := map[string]any{"comment": map[string]string{"raw": req.GetString("comment", "")}}

	data, status, err := op.DoJSON("POST", wpAPI+"/"+id+"/activities", body)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Comment added to work package %s", id)), nil
}

func (s *service) remove(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	id := req.GetString("id", "")

	// Safety net: without confirm=true, describe the target instead of deleting.
	if !req.GetBool("confirm", false) {
		subject := id
		if data, status, _ := op.DoJSON("GET", wpAPI+"/"+id, nil); status == http.StatusOK {
			var wp map[string]any
			json.Unmarshal(data, &wp)
			if subj, ok := wp["subject"].(string); ok {
				subject = fmt.Sprintf("%q (id %s)", subj, id)
			}
		}
		return mcp.NewToolResultError(fmt.Sprintf(
			"Refusing to delete work package %s without confirmation. Re-call op_wp_delete with confirm=true to proceed.", subject)), nil
	}

	data, status, err := op.DoJSON("DELETE", wpAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Work package %s deleted", id)), nil
}

// Tools returns the work package tools.
func Tools(reg *openproject.Registry) []server.ServerTool {
	s := &service{reg: reg}
	ip := optools.InstanceParam()

	return []server.ServerTool{
		{
			Tool: mcp.NewTool("op_wp_list",
				mcp.WithDescription("List/search work packages with optional filters (project, status, type, assignee, full-text)"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("project_id", mcp.Description("Filter by project ID")),
				mcp.WithString("status_id", mcp.Description("Filter by status ID")),
				mcp.WithString("type_id", mcp.Description("Filter by type ID")),
				mcp.WithString("assignee_id", mcp.Description("Filter by assignee user ID")),
				mcp.WithString("query", mcp.Description("Full-text search across subject and description")),
				mcp.WithBoolean("open_only", mcp.Description("Only open (non-closed) work packages")),
				mcp.WithString("sort_by", mcp.Description(`Sort, e.g. [["updatedAt","desc"]]`)),
				mcp.WithNumber("pageSize", mcp.Description("Results per page (default 50)")),
				mcp.WithNumber("offset", mcp.Description("Page number, 1-based (default 1)")),
				ip,
			),
			Handler: s.list,
		},
		{
			Tool: mcp.NewTool("op_wp_get",
				mcp.WithDescription("Get a work package by ID (full detail incl. lockVersion)"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Work package ID"), mcp.Required()),
				ip,
			),
			Handler: s.get,
		},
		{
			Tool: mcp.NewTool("op_wp_create",
				mcp.WithDescription("Create a work package. Use op_meta_types/op_meta_statuses for valid IDs."),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("project_id", mcp.Description("Target project ID"), mcp.Required()),
				mcp.WithString("type_id", mcp.Description("Work package type ID (e.g. Task, Bug)"), mcp.Required()),
				mcp.WithString("subject", mcp.Description("Subject/title"), mcp.Required()),
				mcp.WithString("description", mcp.Description("Description (markdown)")),
				mcp.WithString("status_id", mcp.Description("Initial status ID")),
				mcp.WithString("assignee_id", mcp.Description("Assignee user ID")),
				mcp.WithString("priority_id", mcp.Description("Priority ID")),
				mcp.WithString("parent_id", mcp.Description("Parent work package ID")),
				ip,
			),
			Handler: s.create,
		},
		{
			Tool: mcp.NewTool("op_wp_update",
				mcp.WithDescription("Update a work package. lockVersion is fetched automatically."),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Work package ID"), mcp.Required()),
				mcp.WithString("subject", mcp.Description("New subject")),
				mcp.WithString("description", mcp.Description("New description (markdown)")),
				mcp.WithString("status_id", mcp.Description("New status ID")),
				mcp.WithString("type_id", mcp.Description("New type ID")),
				mcp.WithString("assignee_id", mcp.Description("New assignee user ID")),
				mcp.WithString("priority_id", mcp.Description("New priority ID")),
				ip,
			),
			Handler: s.update,
		},
		{
			Tool: mcp.NewTool("op_wp_add_comment",
				mcp.WithDescription("Add a comment to a work package"),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Work package ID"), mcp.Required()),
				mcp.WithString("comment", mcp.Description("Comment text (markdown)"), mcp.Required()),
				ip,
			),
			Handler: s.addComment,
		},
		{
			Tool: mcp.NewTool("op_wp_delete",
				mcp.WithDescription("Delete a work package permanently (requires confirm=true)"),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(true),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Work package ID"), mcp.Required()),
				mcp.WithBoolean("confirm", mcp.Description("Must be true to actually delete")),
				ip,
			),
			Handler: s.remove,
		},
	}
}

// ── helpers ──

func href(prefix, id string) map[string]string {
	return map[string]string{"href": prefix + id}
}

// linkTitle extracts the human-readable title of a HAL link (e.g. status name).
func linkTitle(wp map[string]any, key string) any {
	links, ok := wp["_links"].(map[string]any)
	if !ok {
		return nil
	}
	link, ok := links[key].(map[string]any)
	if !ok {
		return nil
	}
	return link["title"]
}
