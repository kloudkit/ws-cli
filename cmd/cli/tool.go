package cli

import "github.com/kloudkit/ws-cli/internals/mcp"

func ReadTool(when ...string) *mcp.Spec  { return &mcp.Spec{Access: mcp.Read, When: when} }
func WriteTool(when ...string) *mcp.Spec { return &mcp.Spec{Access: mcp.Write, When: when} }
