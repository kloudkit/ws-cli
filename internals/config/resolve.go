package config

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"

	"github.com/kloudkit/ws-cli/internals/env"
	"github.com/kloudkit/ws-cli/internals/path"
)

type CheckState int

const (
	CheckPreferredSet CheckState = iota
	CheckDeprecatedOnly
	CheckBothSet
	CheckUnset
)

type ResolveSource string

const (
	SourceEnv               ResolveSource = "process"
	SourceDeprecatedAlias   ResolveSource = "alias"
	SourceDefault           ResolveSource = "declared"
	SourceEnvFile           ResolveSource = "file"
	SourceSecretFileDefault ResolveSource = "mount"
)

const defaultSecretConventionRoot = "/run/secrets/workspace"

func SecretConventionPath(key string) string {
	root := env.String("WS__INTERNAL_SECRETS_ROOT", defaultSecretConventionRoot)
	return root + "/" + strings.ToLower(strings.Replace(key, ".", "/", 1))
}

func ReadSecretFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read secret file [%s]: %w", path, err)
	}
	return strings.TrimSuffix(string(data), "\n"), nil
}

func resolveFromFile(prop Property, value string) (string, ResolveSource, error) {
	file := strings.TrimPrefix(value, "file:")
	if file == "" {
		return "", SourceEnv, fmt.Errorf("file: prefix requires a path [%s]", Variable(prop.Key))
	}
	if prop.Type == "path" {
		file = path.ExpandHome(file)
	}
	contents, err := ReadSecretFile(file)
	if err != nil {
		return "", SourceEnv, err
	}
	return contents, SourceEnvFile, nil
}

var (
	DeprecationWriter io.Writer = os.Stderr
	warnedAliases     sync.Map
)

func ResetWarnedAliases() {
	warnedAliases.Clear()
}

func resolveValueAndSource(ref *EnvReference, refErr error, runtimeKey string) (string, ResolveSource, error) {
	raw := env.String(runtimeKey)
	if refErr != nil {
		if raw != "" {
			return raw, SourceEnv, nil
		}
		return "", SourceDefault, refErr
	}
	prop := ref.Properties[runtimeKey]

	read := env.String
	if prop.Type == "boolean" {
		read = func(key string, _ ...string) string { return strings.TrimSpace(env.String(key)) }
	}

	if raw = read(runtimeKey); raw != "" {
		if strings.HasPrefix(raw, "file:") {
			if !prop.FromFile {
				return "", SourceEnv, fmt.Errorf("file: is not accepted on this key [%s]", runtimeKey)
			}
			return resolveFromFile(prop, raw)
		}
		return raw, SourceEnv, nil
	}

	for _, alias := range ref.AliasesByPreferred[runtimeKey] {
		if v := read(alias); v != "" {
			if _, warned := warnedAliases.LoadOrStore(alias, true); !warned {
				fmt.Fprintln(DeprecationWriter, DeprecationLine(alias, runtimeKey))
			}
			return v, SourceDeprecatedAlias, nil
		}
	}

	if prop.Secret {
		contents, err := ReadSecretFile(SecretConventionPath(prop.Key))
		if err == nil {
			return contents, SourceSecretFileDefault, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return "", SourceSecretFileDefault, err
		}
	}

	if prop.Default != nil {
		return *prop.Default, SourceDefault, nil
	}
	return "", SourceDefault, nil
}

func Check(preferred, deprecated string) CheckState {
	preferredSet := env.String(preferred) != ""
	deprecatedSet := deprecated != "" && env.String(deprecated) != ""

	switch {
	case preferredSet && deprecatedSet:
		return CheckBothSet
	case preferredSet:
		return CheckPreferredSet
	case deprecatedSet:
		return CheckDeprecatedOnly
	}
	return CheckUnset
}

func DeprecationLine(alias, preferred string) string {
	return fmt.Sprintf("Deprecated: [%s] use [%s] instead", alias, preferred)
}

func BothSetLine(alias, preferred string) string {
	return fmt.Sprintf("Both [%s] (deprecated) and [%s] are set. Aborting", alias, preferred)
}
