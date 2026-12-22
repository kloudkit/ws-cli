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
	return "WS_" + strings.ToUpper(strings.Replace(key, ".", "_", 1))
}

func (s Settings) Property(key string) (Property, bool, error) {
	if s.err != nil {
		return Property{}, false, s.err
	}

	property, declared := s.reference.Properties[Variable(key)]

	return property, declared, nil
}

func (s Settings) Resolve(key string) (string, ResolveSource, error) {
	value, source, err := s.read(Variable(key))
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

func (s Settings) Int(key string) (int, error) { return parsed(s, key, ParseInt) }

func (s Settings) Bool(key string) (bool, error) { return parsed(s, key, ParseBool) }

func parsed[T any](s Settings, key string, parse func(string) (T, error)) (T, error) {
	value, err := s.String(key)
	if err != nil {
		var zero T
		return zero, err
	}

	return parse(value)
}

func (s Settings) List(key, delimiter string) ([]string, error) {
	property, _, err := s.Property(key)
	if err != nil {
		return nil, err
	}

	value, _, err := s.read(Variable(key))
	if err != nil {
		return nil, err
	}

	if err := property.Validate(value); err != nil {
		return nil, err
	}

	return ParseList(value, cmp.Or(delimiter, property.Delimiter)), nil
}
