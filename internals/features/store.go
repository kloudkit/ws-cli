package features

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

const storePackage = "ws-feature-"

var (
	ErrNoStores = errors.New("no feature stores configured (set WS_FEATURES_STORES)")
	storeClient = &http.Client{Timeout: 5 * time.Second}
)

func Stores() ([]string, error) {
	return config.Load().List("features.stores", "")
}

func HasStores() bool {
	stores, _ := Stores()

	return len(stores) > 0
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
	if !HasStores() {
		return nil, ErrNoStores
	}

	var stdout, stderr bytes.Buffer

	cmd := exec.Command("pixi", "search", "--json", "--platform", "noarch", storePackage+"*")
	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		if strings.Contains(stderr.String(), "no packages found") {
			return nil, nil
		}

		return nil, fmt.Errorf("cannot search the feature stores: %s", config.MaskCredentials(strings.TrimSpace(stderr.String())))
	}

	var subdirs map[string][]struct{ Name, Version, Channel string }
	if err := json.Unmarshal(stdout.Bytes(), &subdirs); err != nil {
		return nil, fmt.Errorf("cannot parse the store search: %w", err)
	}

	var found []*Feature
	for _, records := range subdirs {
		for _, r := range records {
			found = append(found, &Feature{Name: strings.TrimPrefix(r.Name, storePackage), Description: r.Version + " from " + config.MaskCredentials(r.Channel), Source: SourceStore})
		}
	}

	return Merge(nil, found), nil
}

func Merge(first, second []*Feature) []*Feature {
	all := append(slices.Clone(first), second...)
	slices.SortStableFunc(all, func(a, b *Feature) int { return strings.Compare(a.Name, b.Name) })

	return slices.CompactFunc(all, func(a, b *Feature) bool { return a.Name == b.Name })
}

func InstallFromStore(name string) (string, error) {
	env := storePackage + name
	playbook := filepath.Join(os.Getenv("PIXI_HOME"), "envs", env, "share", "workspace", "features.d", name+".yaml")

	if _, err := os.Stat(playbook); err == nil {
		return playbook, nil
	}

	cmd := exec.Command("pixi", "global", "install", "--environment", env, env)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr

	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("feature [%s] is not local, and installing [%s] from the feature stores failed: %w", name, env, err)
	}

	return playbook, nil
}
