package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/kloudkit/ws-cli/internals/env"
)

type Property struct {
	Type            string  `json:"type"`
	Default         *string `json:"-"`
	Delimiter       string  `json:"delimiter"`
	Pattern         string  `json:"pattern"`
	Description     string  `json:"description"`
	LongDescription string  `json:"longDescription"`
	Secret          bool    `json:"secret"`
	FromFile        bool    `json:"fromFile"`
	Group           string  `json:"-"`
	Name            string  `json:"-"`
}

type Deprecation struct {
	Use     string `json:"use"`
	Message string `json:"message"`
	Removed string `json:"removed"`
}

type EnvReference struct {
	Properties         map[string]Property
	Deprecations       map[string]Deprecation
	AliasesByPreferred map[string][]string
}

func RuntimeKey(group, prop string) string {
	return "WS_" + strings.ToUpper(group) + "_" + strings.ToUpper(prop)
}

var references sync.Map

func LoadEnvReference() (*EnvReference, error) {
	path := env.String("WS__INTERNAL_ENV_REFERENCE", DefaultEnvReferencePath)
	load, _ := references.LoadOrStore(path, sync.OnceValues(func() (*EnvReference, error) { return readEnvReference(path) }))

	return load.(func() (*EnvReference, error))()
}

func readEnvReference(path string) (*EnvReference, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read [%s]: %w", path, err)
	}
	return parseEnvReference(data)
}

func parseEnvReference(data []byte) (*EnvReference, error) {
	var raw struct {
		Envs map[string]struct {
			Properties map[string]struct {
				Property
				Default any `json:"default"`
			} `json:"properties"`
		} `json:"envs"`
		Deprecated map[string]Deprecation `json:"deprecated"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	if err := decoder.Decode(&raw); err != nil {
		return nil, fmt.Errorf("cannot parse env reference: %w", err)
	}

	ref := &EnvReference{
		Properties:         map[string]Property{},
		Deprecations:       raw.Deprecated,
		AliasesByPreferred: map[string][]string{},
	}

	for groupKey, group := range raw.Envs {
		for propKey, prop := range group.Properties {
			var def *string
			if prop.Default != nil {
				s := fmt.Sprint(prop.Default)
				def = &s
			}

			property := prop.Property
			property.Default, property.Group, property.Name = def, groupKey, propKey
			ref.Properties[RuntimeKey(groupKey, propKey)] = property
		}
	}

	for alias, dep := range ref.Deprecations {
		if dep.Removed != "" {
			continue
		}
		canonical, err := resolveCanonical(alias, dep.Use, ref.Deprecations)
		if err != nil {
			return nil, err
		}
		if canonical != "" {
			ref.AliasesByPreferred[canonical] = append(ref.AliasesByPreferred[canonical], alias)
		}
	}

	return ref, nil
}

func resolveCanonical(start, target string, deprecations map[string]Deprecation) (string, error) {
	seen := map[string]bool{start: true}
	for current := target; current != ""; current = deprecations[current].Use {
		if seen[current] {
			return "", fmt.Errorf("deprecation cycle through [%s]", current)
		}
		seen[current] = true
		if _, isAlias := deprecations[current]; !isAlias {
			return current, nil
		}
	}
	return "", nil
}

func (p Property) Validate(value string) error {
	if p.Secret || value == "" {
		return nil
	}

	key := RuntimeKey(p.Group, p.Name)

	var err error
	switch p.Type {
	case "integer":
		_, err = ParseInt(value)
	case "boolean":
		_, err = ParseBool(value)
	case "path":
		if strings.IndexFunc(value, unicode.IsControl) >= 0 {
			err = fmt.Errorf("path contains a control character")
		}
	}
	if err != nil {
		return fmt.Errorf("env [%s]: %w", key, err)
	}

	if p.Pattern == "" {
		return nil
	}

	re, err := regexp.Compile("^(?:" + p.Pattern + ")$")
	if err != nil {
		return fmt.Errorf("env [%s]: invalid declared pattern %q: %w", key, p.Pattern, err)
	}

	tokens := []string{value}
	if p.Delimiter != "" {
		tokens = ParseList(value, p.Delimiter)
	}

	for _, token := range tokens {
		if !re.MatchString(token) {
			return fmt.Errorf("env [%s]: value [%s] rejected by pattern", key, token)
		}
	}

	return nil
}

func ParseBool(s string) (bool, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1", "true":
		return true, nil
	case "0", "false":
		return false, nil
	}
	return false, fmt.Errorf("not a boolean: %q (accepted: 1/true or 0/false)", s)
}

func ParseInt(s string) (int64, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("not an integer: %q", s)
	}
	return n, nil
}

func ParseList(s, delim string) []string {
	if s == "" {
		return nil
	}
	if delim == "" || delim == " " {
		return strings.Fields(s)
	}
	out := []string{}
	for p := range strings.SplitSeq(s, delim) {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
