package docs

import (
	"io/fs"
	"path/filepath"
	"strings"

	"github.com/kloudkit/ws-cli/internals/mcp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"go.yaml.in/yaml/v4"
)

type Option struct {
	Name      string `yaml:"name"`
	Shorthand string `yaml:"shorthand,omitempty"`
	Default   string `yaml:"default,omitempty"`
	Usage     string `yaml:"usage,omitempty"`
}

type MCP struct {
	Name   string   `yaml:"name"`
	Access string   `yaml:"access"`
	When   []string `yaml:"when,omitempty"`
	Flags  []string `yaml:"flags,omitempty"`
}

type Command struct {
	Name        string    `yaml:"name"`
	Since       string    `yaml:"since,omitempty"`
	Deprecated  string    `yaml:"deprecated,omitempty"`
	Synopsis    string    `yaml:"synopsis,omitempty"`
	Description string    `yaml:"description,omitempty"`
	Usage       string    `yaml:"usage,omitempty"`
	Aliases     []string  `yaml:"aliases,omitempty"`
	Example     string    `yaml:"example,omitempty"`
	Guide       string    `yaml:"guide,omitempty"`
	Output      string    `yaml:"output,omitempty"`
	MCP         *MCP      `yaml:"mcp,omitempty"`
	Options     []Option  `yaml:"options,omitempty"`
	Commands    []Command `yaml:"commands,omitempty"`
}

func Serialize(root *cobra.Command, outputs fs.FS) ([]byte, error) {
	return yaml.Marshal(walk(root, outputs))
}

func outputOf(c *cobra.Command, outputs fs.FS) string {
	_, path, _ := strings.Cut(c.CommandPath(), " ")

	output, err := fs.ReadFile(outputs, strings.ReplaceAll(path, " ", "-")+".txt")
	if err != nil {
		return ""
	}

	return strings.Trim(string(output), "\n") + "\n"
}

func walk(c *cobra.Command, outputs fs.FS) Command {
	command := Command{
		Name:        c.CommandPath(),
		Since:       c.Annotations["since"],
		Deprecated:  c.Annotations["deprecated"],
		Synopsis:    c.Short,
		Description: c.Long,
		Aliases:     c.Aliases,
		Example:     c.Example,
		Guide:       c.Annotations["guide"],
		Output:      outputOf(c, outputs),
	}

	if command.Deprecated != "" {
		command.Since = ""
	}

	if !c.HasSubCommands() && c.Runnable() {
		command.Usage = c.UseLine()
	}

	if spec, exposed := mcp.SpecOf(c); exposed {
		command.MCP = &MCP{Name: mcp.ToolName(c), Access: string(spec.Access), Flags: spec.Flags}
		for _, term := range spec.When {
			command.MCP.When = append(command.MCP.When, term.String())
		}
	}

	c.NonInheritedFlags().VisitAll(func(f *pflag.Flag) {
		if f.Hidden {
			return
		}

		def := f.DefValue
		if filepath.IsAbs(def) {
			def = ""
		}

		command.Options = append(command.Options, Option{
			Name:      f.Name,
			Shorthand: f.Shorthand,
			Default:   def,
			Usage:     f.Usage,
		})
	})

	for _, child := range c.Commands() {
		if !child.IsAvailableCommand() || child.IsAdditionalHelpTopicCommand() {
			continue
		}

		command.Commands = append(command.Commands, walk(child, outputs))
	}

	return command
}
