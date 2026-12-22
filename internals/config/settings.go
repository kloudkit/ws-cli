package config

import (
	"cmp"
	"strings"

	"github.com/kloudkit/ws-cli/internals/path"
)

type Settings struct {
	reference *EnvReference
	err       error
}

func Load() Settings {
	reference, err := LoadEnvReference()

	return Settings{reference, err}
}

func Variable(key string) string {
	group, name, _ := strings.Cut(key, ".")

	return RuntimeKey(group, name)
}

func (s Settings) Property(key string) (Property, bool, error) {
	if s.err != nil {
		return Property{}, false, s.err
	}

	property, declared := s.reference.Properties[Variable(key)]

	return property, declared, nil
}

func (s Settings) Resolve(key string) (string, ResolveSource, error) {
	value, source, err := resolveValueAndSource(s.reference, s.err, Variable(key))
	if err != nil {
		return value, source, err
	}

	property, declared, err := s.Property(key)
	if err != nil || !declared {
		return value, source, nil
	}

	if property.Type == "path" && source != SourceEnvFile && source != SourceSecretFileDefault {
		value = path.ExpandHome(value)
	}

	return value, source, property.Validate(value)
}

func (s Settings) String(key string) (string, error) {
	value, _, err := s.Resolve(key)

	return value, err
}

func (s Settings) Int(key string) (int, error) {
	value, err := s.String(key)
	if err != nil {
		return 0, err
	}

	parsed, err := ParseInt(value)

	return int(parsed), err
}

func (s Settings) IntOr(key string, fallback int) int {
	if value, err := s.Int(key); err == nil {
		return value
	}

	return fallback
}

func (s Settings) Bool(key string) (bool, error) {
	value, err := s.String(key)
	if err != nil {
		return false, err
	}

	return ParseBool(value)
}

func (s Settings) List(key, delimiter string) ([]string, error) {
	property, declared, err := s.Property(key)
	if err != nil {
		return nil, err
	}

	value, _, err := resolveValueAndSource(s.reference, nil, Variable(key))
	if err != nil {
		return nil, err
	}

	if declared {
		if err := property.Validate(value); err != nil {
			return nil, err
		}
	}

	return ParseList(value, cmp.Or(delimiter, property.Delimiter)), nil
}
