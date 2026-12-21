package features

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gotest.tools/v3/assert"
)

const _search = `{
  "noarch": [
    {"name": "ws-feature-redis", "version": "1.0.0", "channel": "oci://fs.internal/team/"},
    {"name": "ws-feature-redis", "version": "1.0.0", "channel": "oci://fs.internal/team/"},
    {"name": "ws-feature-hello", "version": "2.0.0", "channel": "oci://fs.internal/kloudkit/"}
  ]
}`

func _fakePixi(t *testing.T, script string) string {
	t.Helper()

	dir := t.TempDir()
	path := filepath.Join(dir, "pixi")
	assert.NilError(t, os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o755))

	original := pixi
	pixi = path
	t.Cleanup(func() { pixi = original })

	return dir
}

func TestProbe(t *testing.T) {
	cases := map[string]struct {
		status int
		err    string
	}{
		"Answers":      {http.StatusOK, ""},
		"AsksForLogin": {http.StatusUnauthorized, ""},
		"Refuses":      {http.StatusNotFound, "status 404"},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, r.URL.Path, "/v2/")
				w.WriteHeader(c.status)
			}))
			t.Cleanup(srv.Close)

			original := storeClient
			storeClient = srv.Client()
			t.Cleanup(func() { storeClient = original })

			err := Probe("oci://" + strings.TrimPrefix(srv.URL, "https://") + "/kloudkit")
			if c.err == "" {
				assert.NilError(t, err)
			} else {
				assert.ErrorContains(t, err, c.err)
			}
		})
	}

	for _, channel := range []string{"https://fs.internal/kloudkit", "oci:///kloudkit", "%"} {
		assert.ErrorContains(t, Probe(channel), "not an oci:// channel", channel)
	}
}

func TestStoreFeatures(t *testing.T) {
	_fakePixi(t, "cat <<'EOF'\n"+_search+"\nEOF\n")

	found, err := StoreFeatures()
	assert.NilError(t, err)
	assert.DeepEqual(t, found, []*Feature{
		{Name: "hello", Description: "2.0.0 from oci://fs.internal/kloudkit/", Source: SourceStore},
		{Name: "redis", Description: "1.0.0 from oci://fs.internal/team/", Source: SourceStore},
	})
}

func TestStoreFeaturesErrors(t *testing.T) {
	_fakePixi(t, "echo '  × no packages found matching' >&2; exit 1\n")

	found, err := StoreFeatures()
	assert.NilError(t, err)
	assert.Equal(t, len(found), 0)

	_fakePixi(t, "echo 'failed to query the channels' >&2; exit 1\n")

	_, err = StoreFeatures()
	assert.ErrorContains(t, err, "failed to query the channels")
}

func TestInstallFromStore(t *testing.T) {
	home := t.TempDir()
	t.Setenv("PIXI_HOME", home)

	playbook := filepath.Join(home, "envs", "ws-feature-redis", "share", "workspace", "features.d", "redis.yaml")
	_fakePixi(t, `[ "$*" = "global install --environment ws-feature-redis ws-feature-redis" ] || exit 1
mkdir -p "$(dirname "`+playbook+`")" && touch "`+playbook+`"
`)

	path, err := InstallFromStore("redis")
	assert.NilError(t, err)
	assert.Equal(t, path, playbook)

	_fakePixi(t, "exit 1\n")

	path, err = InstallFromStore("redis")
	assert.NilError(t, err)
	assert.Equal(t, path, playbook)

	_, err = InstallFromStore("ghost")
	assert.ErrorContains(t, err, "installing [ws-feature-ghost] from the feature stores failed")

	_fakePixi(t, "exit 0\n")

	_, err = InstallFromStore("empty")
	assert.ErrorContains(t, err, "holds no playbook")
}
