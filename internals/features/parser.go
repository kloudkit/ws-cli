package features

import (
	"fmt"
	"iter"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v4"
)

type FeatureSource string

const (
	SourceSystem   FeatureSource = "system"
	SourceUser     FeatureSource = "user"
	SourceOverride FeatureSource = "override"
	SourceStore    FeatureSource = "store"
)

type Option struct {
	Name    string `json:"name"`
	Default string `json:"default"`
}

type Feature struct {
	Name        string        `json:"name"`
	Description string        `json:"description"`
	Options     []Option      `json:"options"`
	Source      FeatureSource `json:"source"`
}

type SkippableSection struct {
	Flag, Key, Desc, TasksFrom string
}

var SkippableSections = []SkippableSection{
	{"skip-extensions", "skip_extensions", "Skip installing VS Code extensions", "vscode_extensions"},
	{"skip-completion", "skip_completion", "Skip configuring shell completion", "cli_completion"},
	{"skip-repository", "skip_repository", "Skip enabling the vendor APT repository", "apt_repository"},
}

var roleIncludes = []string{"include_role", "import_role", "ansible.builtin.include_role", "ansible.builtin.import_role"}

type ListResult struct {
	Features []*Feature
	Warnings []string
}

var jinjaExpr = regexp.MustCompile(`\s*\{\{.*?\}\}`)

func ParseFeatureFile(filePath string) (*Feature, error) {
	data, err := os.ReadFile(filePath)
	if err != nil {
		return nil, fmt.Errorf("failed to read file %s: %w", filePath, err)
	}

	var plays []struct {
		Name  string    `yaml:"name"`
		Vars  yaml.Node `yaml:"vars"`
		Tasks yaml.Node `yaml:"tasks"`
	}
	if err := yaml.Unmarshal(data, &plays); err != nil {
		return nil, fmt.Errorf("failed to parse YAML from %s: %w", filePath, err)
	}

	if len(plays) == 0 {
		return nil, fmt.Errorf("no playbook tasks found in %s", filePath)
	}

	declared := map[string]string{}
	for key, value := range pairs(&plays[0].Vars) {
		declared[key] = displayDefault(value)
	}

	var options []Option
	for _, name := range slices.Sorted(maps.Keys(declared)) {
		if !strings.HasPrefix(name, "_") {
			options = append(options, Option{Name: name, Default: declared[name]})
		}
	}

	included := map[string]bool{}
	for _, play := range plays {
		collectRoleTasks(&play.Tasks, included)
	}

	for _, section := range SkippableSections {
		if _, ok := declared[section.Key]; !ok && included[section.TasksFrom] {
			options = append(options, Option{Name: section.Key, Default: "false"})
		}
	}

	return &Feature{
		Name:        strings.TrimSuffix(filepath.Base(filePath), ".yaml"),
		Description: strings.TrimSpace(jinjaExpr.ReplaceAllString(plays[0].Name, "")),
		Options:     options,
	}, nil
}

func pairs(mapping *yaml.Node) iter.Seq2[string, *yaml.Node] {
	return func(yield func(string, *yaml.Node) bool) {
		if mapping.Kind != yaml.MappingNode {
			return
		}

		for i := 0; i+1 < len(mapping.Content); i += 2 {
			if key := mapping.Content[i]; key.Kind == yaml.ScalarNode && !yield(key.Value, mapping.Content[i+1]) {
				return
			}
		}
	}
}

func lookup(mapping *yaml.Node, name string) string {
	for key, value := range pairs(mapping) {
		if key == name && value.Kind == yaml.ScalarNode {
			return value.Value
		}
	}

	return ""
}

func collectRoleTasks(tasks *yaml.Node, included map[string]bool) {
	if tasks.Kind != yaml.SequenceNode {
		return
	}

	for _, task := range tasks.Content {
		for key, value := range pairs(task) {
			switch {
			case key == "block" || key == "rescue" || key == "always":
				collectRoleTasks(value, included)
			case slices.Contains(roleIncludes, key) && lookup(value, "name") == "workspace":
				included[strings.TrimSuffix(lookup(value, "tasks_from"), ".yaml")] = true
			}
		}
	}
}

func displayDefault(node *yaml.Node) string {
	switch {
	case node.Kind == yaml.AliasNode && node.Alias != nil:
		return displayDefault(node.Alias)
	case node.Kind == yaml.SequenceNode || node.Kind == yaml.MappingNode:
		out, err := yaml.Marshal(flowStyle(node))
		if err != nil {
			return ""
		}

		return strings.TrimSpace(string(out))
	case node.ShortTag() == "!!null":
		return "null"
	case node.Value == "":
		return `""`
	default:
		return node.Value
	}
}

func flowStyle(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode && node.Alias != nil {
		return flowStyle(node.Alias)
	}

	out := *node
	out.Anchor, out.HeadComment, out.LineComment, out.FootComment = "", "", "", ""
	out.Content = make([]*yaml.Node, len(node.Content))

	if out.Kind == yaml.SequenceNode || out.Kind == yaml.MappingNode {
		out.Style |= yaml.FlowStyle
	}

	for i, child := range node.Content {
		out.Content[i] = flowStyle(child)
	}

	return &out
}

func resolveOwner(dirs []string, name string) (string, FeatureSource, error) {
	owner, ownerIdx, present := "", -1, 0

	for idx, dir := range dirs {
		candidate := filepath.Join(dir, name+".yaml")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			owner, ownerIdx = candidate, idx
			present++
		}
	}

	switch {
	case owner == "":
		return "", "", fmt.Errorf("feature '%s' not found", name)
	case len(dirs) < 2 || ownerIdx < len(dirs)-1:
		return owner, SourceSystem, nil
	case present > 1:
		return owner, SourceOverride, nil
	default:
		return owner, SourceUser, nil
	}
}

func ResolveFeaturePath(dirs []string, name string) (string, error) {
	owner, _, err := resolveOwner(dirs, name)
	return owner, err
}

func InfoFeature(dirs []string, name string) (*Feature, error) {
	owner, source, err := resolveOwner(dirs, name)
	if err != nil {
		return nil, err
	}

	feature, err := ParseFeatureFile(owner)
	if err != nil {
		return nil, err
	}

	feature.Source = source

	return feature, nil
}

func ListFeatures(dirs []string) (*ListResult, error) {
	names := map[string]bool{}

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("failed to read features directory %s: %w", dir, err)
		}

		for _, entry := range entries {
			if name, ok := strings.CutSuffix(entry.Name(), ".yaml"); ok && !entry.IsDir() {
				names[name] = true
			}
		}
	}

	result := &ListResult{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		feature, err := InfoFeature(dirs, name)
		if err != nil {
			result.Warnings = append(result.Warnings, fmt.Sprintf("skipped %s.yaml: %v", name, err))
			continue
		}

		result.Features = append(result.Features, feature)
	}

	return result, nil
}
