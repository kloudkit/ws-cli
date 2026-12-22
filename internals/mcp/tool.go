package mcp

import (
	"strings"
	"sync"

	"github.com/spf13/cobra"
)

type Access string

const (
	Read  Access = "read"
	Write Access = "write"
)

type Spec struct {
	Access Access
	When   []string
	Flags  []string
}

var exposed sync.Map

func Expose(cmd *cobra.Command, spec Spec) { exposed.Store(cmd, spec) }

func SpecOf(cmd *cobra.Command) (Spec, bool) {
	value, _ := exposed.Load(cmd)
	spec, found := value.(Spec)

	return spec, found
}

func ToolName(cmd *cobra.Command) string {
	return toolName(commandPath(cmd))
}

func toolName(path []string) string {
	return strings.ReplaceAll(strings.Join(path, "_"), "-", "_")
}

func commandPath(cmd *cobra.Command) []string {
	return strings.Fields(cmd.CommandPath())[1:]
}
