package timeentries

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"openproject-mcp/internal/openproject"
	"openproject-mcp/internal/optools"
)

const timeAPI = "/time_entries"

type service struct {
	reg *openproject.Registry
}

func (s *service) list(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	var filters []openproject.Filter
	if v := req.GetString("work_package_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "work_package", Operator: "=", Values: []string{v}})
	}
	if v := req.GetString("project_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "project", Operator: "=", Values: []string{v}})
	}
	if v := req.GetString("user_id", ""); v != "" {
		filters = append(filters, openproject.Filter{Name: "user", Operator: "=", Values: []string{v}})
	}

	query, err := openproject.CollectionQuery(filters, map[string]string{
		"pageSize": optools.PageParam(req, "pageSize", 50),
		"offset":   optools.PageParam(req, "offset", 1),
	})
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	data, status, err := op.DoJSON("GET", timeAPI+query, nil)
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
		var t map[string]any
		json.Unmarshal(el, &t)
		compact = append(compact, map[string]any{
			"id":      t["id"],
			"hours":   t["hours"],
			"spentOn": t["spentOn"],
			"comment": commentRaw(t),
		})
	}
	return optools.JSONResult(map[string]any{"total": total, "time_entries": compact}), nil
}

func (s *service) create(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	op, err := s.reg.GetClient(req.GetString("instance", ""))
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}

	hours := req.GetFloat("hours", 0)
	if hours <= 0 {
		return mcp.NewToolResultError("hours must be greater than 0"), nil
	}

	body := map[string]any{"hours": isoDuration(hours)}
	if v := req.GetString("comment", ""); v != "" {
		body["comment"] = map[string]string{"raw": v}
	}
	if v := req.GetString("spent_on", ""); v != "" {
		body["spentOn"] = v
	}
	links := map[string]any{
		"workPackage": map[string]string{"href": "/api/v3/work_packages/" + req.GetString("work_package_id", "")},
	}
	if v := req.GetString("activity_id", ""); v != "" {
		links["activity"] = map[string]string{"href": "/api/v3/time_entries/activities/" + v}
	}
	body["_links"] = links

	data, status, err := op.DoJSON("POST", timeAPI, body)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusCreated && status != http.StatusOK {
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
	if !req.GetBool("confirm", false) {
		return mcp.NewToolResultError(fmt.Sprintf(
			"Refusing to delete time entry %s without confirmation. Re-call op_time_delete with confirm=true to proceed.", id)), nil
	}

	data, status, err := op.DoJSON("DELETE", timeAPI+"/"+id, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if status != http.StatusNoContent && status != http.StatusOK {
		return mcp.NewToolResultError(fmt.Sprintf("HTTP %d: %s", status, string(data))), nil
	}
	return mcp.NewToolResultText(fmt.Sprintf("Time entry %s deleted", id)), nil
}

// Tools returns the time tracking tools.
func Tools(reg *openproject.Registry) []server.ServerTool {
	s := &service{reg: reg}
	ip := optools.InstanceParam()

	return []server.ServerTool{
		{
			Tool: mcp.NewTool("op_time_list",
				mcp.WithDescription("List time entries, filtered by work package, project or user"),
				mcp.WithReadOnlyHintAnnotation(true),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("work_package_id", mcp.Description("Filter by work package ID")),
				mcp.WithString("project_id", mcp.Description("Filter by project ID")),
				mcp.WithString("user_id", mcp.Description("Filter by user ID")),
				mcp.WithNumber("pageSize", mcp.Description("Results per page (default 50)")),
				mcp.WithNumber("offset", mcp.Description("Page number, 1-based (default 1)")),
				ip,
			),
			Handler: s.list,
		},
		{
			Tool: mcp.NewTool("op_time_create",
				mcp.WithDescription("Log time on a work package"),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(false),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("work_package_id", mcp.Description("Work package to log time on"), mcp.Required()),
				mcp.WithNumber("hours", mcp.Description("Hours spent (e.g. 1.5)"), mcp.Required()),
				mcp.WithString("comment", mcp.Description("Comment (markdown)")),
				mcp.WithString("spent_on", mcp.Description("Date (YYYY-MM-DD); defaults to today")),
				mcp.WithString("activity_id", mcp.Description("Time entry activity ID (optional)")),
				ip,
			),
			Handler: s.create,
		},
		{
			Tool: mcp.NewTool("op_time_delete",
				mcp.WithDescription("Delete a time entry (requires confirm=true)"),
				mcp.WithReadOnlyHintAnnotation(false),
				mcp.WithDestructiveHintAnnotation(true),
				mcp.WithOpenWorldHintAnnotation(true),
				mcp.WithString("id", mcp.Description("Time entry ID"), mcp.Required()),
				mcp.WithBoolean("confirm", mcp.Description("Must be true to actually delete")),
				ip,
			),
			Handler: s.remove,
		},
	}
}

// ── helpers ──

// isoDuration converts a fractional hour count into an ISO 8601 duration
// (e.g. 1.5 -> "PT1H30M"), the format OpenProject expects for `hours`.
func isoDuration(hours float64) string {
	totalMinutes := int(math.Round(hours * 60))
	h := totalMinutes / 60
	m := totalMinutes % 60
	switch {
	case h > 0 && m > 0:
		return fmt.Sprintf("PT%dH%dM", h, m)
	case h > 0:
		return fmt.Sprintf("PT%dH", h)
	default:
		return fmt.Sprintf("PT%dM", m)
	}
}

func commentRaw(t map[string]any) any {
	c, ok := t["comment"].(map[string]any)
	if !ok {
		return nil
	}
	return c["raw"]
}
