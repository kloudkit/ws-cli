package mcp

import (
	"strings"
	"sync"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/spf13/cobra"
)

type Access string

const (
	Read  Access = "read"
	Write Access = "write"
)

type Spec struct {
	Access Access
	When   []config.Condition
	Flags  []string
}

var exposed sync.Map

func Expose(cmd *cobra.Command, spec Spec) { exposed.Store(cmd, spec) }

func SpecOf(cmd *cobra.Command) (Spec, bool) {
	spec, found := exposed.Load(cmd)
	if !found {
		return Spec{}, false
	}

	return spec.(Spec), true
}

func ToolName(cmd *cobra.Command) string {
	return toolName(commandPath(cmd))
}

func toolName(path []string) string {
	return strings.ReplaceAll(strings.Join(path, "_"), "-", "_")
}

func commandPath(cmd *cobra.Command) []string {
	if !cmd.HasParent() {
		return nil
	}

	return append(commandPath(cmd.Parent()), cmd.Name())
}
