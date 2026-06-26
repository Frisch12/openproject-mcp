// Package optools holds small helpers shared by all OpenProject domain packages:
// MCP result formatting and request-parameter parsing.
package optools

import (
	"encoding/json"
	"strconv"

	"github.com/mark3labs/mcp-go/mcp"
)

// InstanceParam is the optional instance selector shared by every tool.
func InstanceParam() mcp.ToolOption {
	return mcp.WithString("instance", mcp.Description("Instance name (omit for default)"))
}

// PageParam reads a positive integer parameter, falling back to def.
func PageParam(req mcp.CallToolRequest, key string, def int) string {
	v := req.GetInt(key, def)
	if v <= 0 {
		v = def
	}
	return strconv.Itoa(v)
}

// JSONResult marshals v as indented JSON text.
func JSONResult(v any) *mcp.CallToolResult {
	b, _ := json.MarshalIndent(v, "", "  ")
	return mcp.NewToolResultText(string(b))
}

// RawResult pretty-prints a raw JSON response, or returns it verbatim if it
// does not parse as JSON.
func RawResult(data []byte) *mcp.CallToolResult {
	var v any
	if json.Unmarshal(data, &v) == nil {
		b, _ := json.MarshalIndent(v, "", "  ")
		return mcp.NewToolResultText(string(b))
	}
	return mcp.NewToolResultText(string(data))
}
