package path

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/kloudkit/ws-cli/internals/env"
)

func GetHomeDirectory(segments ...string) string {
	return filepath.Join(append([]string{env.Home()}, segments...)...)
}

func ResolveConfigPath(configPath string) string {
	if strings.HasPrefix(configPath, "/") {
		return configPath
	}

	return GetHomeDirectory(configPath)
}

func ExpandHome(path string) string {
	if path == "~" {
		return env.Home()
	}

	if after, ok := strings.CutPrefix(path, "~/"); ok {
		return env.Home() + "/" + after
	}

	return path
}

func Expand(path string) string {
	return ExpandHome(filepath.Clean(os.ExpandEnv(path)))
}

func ShortenHomePath(path_ string) string {
	homeDir := GetHomeDirectory()

	if after, ok := strings.CutPrefix(path_, homeDir); ok {
		return "~" + after
	}

	return path_
}
