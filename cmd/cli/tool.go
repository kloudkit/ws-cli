package cli

import (
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/mcp"
)

type Tool struct {
	access mcp.Access
	when   []config.Condition
}

func ReadTool() *Tool  { return &Tool{access: mcp.Read} }
func WriteTool() *Tool { return &Tool{access: mcp.Write} }

func (t *Tool) When(terms ...string) *Tool {
	for _, term := range terms {
		condition, err := config.ParseCondition(term)
		if err != nil {
			panic(err)
		}

		t.when = append(t.when, condition)
	}

	return t
}

func (t *Tool) spec(flags Flags) mcp.Spec {
	spec := mcp.Spec{Access: t.access, When: t.when}

	for _, f := range flags {
		if f.forAgents {
			spec.Flags = append(spec.Flags, f.name)
		}
	}

	return spec
}
