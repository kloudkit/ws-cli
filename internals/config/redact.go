package config

import (
	"regexp"
	"strings"
)

const Redacted = "<redacted>"

var authority = regexp.MustCompile(`^[^\s/?#]*`)

func (p Property) Display(value string) string {
	if p.Secret && value != "" {
		return Redacted
	}

	return MaskCredentials(value)
}

func (r *EnvReference) Display(key, value string) string {
	seen := map[string]bool{}
	for r.Deprecations[key].Use != "" && !seen[key] {
		seen[key] = true
		key = r.Deprecations[key].Use
	}

	property, declared := r.Properties[key]
	if !declared {
		return "(undeclared)"
	}

	return property.Display(value)
}

func MaskCredentials(value string) string {
	parts := strings.SplitAfter(value, "://")
	for i := 1; i < len(parts); i++ {
		parts[i] = maskAuthority(parts[i])
	}

	return strings.Join(parts, "")
}

func maskAuthority(rest string) string {
	host := authority.FindString(rest)
	if at := strings.LastIndex(host, "@"); at >= 0 {
		return "***" + rest[at:]
	}

	word := rest
	if end := strings.IndexAny(rest, " \t\r\n"); end >= 0 {
		word = rest[:end]
	}

	_, port, found := strings.Cut(host, ":")
	if at := strings.LastIndex(word, "@"); found && at >= 0 && strings.Trim(port, "0123456789") != "" {
		return "***" + rest[at:]
	}

	return rest
}
