package features

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/internals/config"
)

const (
	SourceStore  FeatureSource = "store"
	storePackage               = "ws-feature-"
)

var (
	pixi        = "pixi"
	storeClient = &http.Client{Timeout: 5 * time.Second}
)

func Stores() ([]string, error) {
	return config.ResolveListKey(config.RuntimeKey("features", "stores"), "")
}

func Probe(channel string) error {
	parsed, err := url.Parse(channel)
	if err != nil || parsed.Scheme != "oci" || parsed.Host == "" {
		return fmt.Errorf("not an oci:// channel")
	}

	resp, err := storeClient.Get("https://" + parsed.Host + "/v2/")
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusUnauthorized {
		return fmt.Errorf("status %d", resp.StatusCode)
	}

	return nil
}

func StoreFeatures() ([]*Feature, error) {
	var stdout, stderr bytes.Buffer

	cmd := exec.Command(pixi, "search", "--json", "--platform", "noarch", storePackage+"*")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "no packages found") {
			return nil, nil
		}

		return nil, fmt.Errorf("failed to search the feature stores: %s", strings.TrimSpace(stderr.String()))
	}

	var subdirs map[string][]struct{ Name, Version, Channel string }
	if err := json.Unmarshal(stdout.Bytes(), &subdirs); err != nil {
		return nil, fmt.Errorf("failed to parse the store search: %w", err)
	}

	found := map[string]*Feature{}
	for _, records := range subdirs {
		for _, record := range records {
			name := strings.TrimPrefix(record.Name, storePackage)
			if _, seen := found[name]; !seen {
				found[name] = &Feature{Name: name, Description: record.Version + " from " + record.Channel, Source: SourceStore}
			}
		}
	}

	result := make([]*Feature, 0, len(found))
	for _, name := range slices.Sorted(maps.Keys(found)) {
		result = append(result, found[name])
	}

	return result, nil
}

func InstallFromStore(name string) (string, error) {
	env := storePackage + name
	playbook := filepath.Join(os.Getenv("PIXI_HOME"), "envs", env, "share", "workspace", "features.d", name+".yaml")

	if _, err := os.Stat(playbook); err == nil {
		return playbook, nil
	}

	cmd := exec.Command(pixi, "global", "install", "--environment", env, env)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("feature '%s' is not local, and installing [%s] from the feature stores failed: %w", name, env, err)
	}

	if _, err := os.Stat(playbook); err != nil {
		return "", fmt.Errorf("package [%s] holds no playbook [%s]", env, playbook)
	}

	return playbook, nil
}
