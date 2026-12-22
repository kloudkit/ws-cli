package features

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

const _search = `cat <<'EOF'
{"noarch": [
  {"name": "ws-feature-redis", "version": "1.0.0", "channel": "oci://fs.internal/team/"},
  {"name": "ws-feature-redis", "version": "0.9.0", "channel": "oci://fs.internal/team/"},
  {"name": "ws-feature-hello", "version": "2.0.0", "channel": "oci://fs.internal/kloudkit/"}
]}
EOF`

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
	cases := map[string]struct {
		stores, pixi string
		want         []string
		err          string
	}{
		"Found":     {"oci://fs.internal/team", _search, []string{"hello 2.0.0 from oci://fs.internal/kloudkit/", "redis 1.0.0 from oci://fs.internal/team/"}, ""},
		"None":      {"oci://fs.internal/team", "echo '  × no packages found matching' >&2; exit 1", nil, ""},
		"Fails":     {"oci://fs.internal/team", "echo 'failed to query the channels' >&2; exit 1", nil, "failed to query the channels"},
		"Masks":     {"oci://fs.internal/team", strings.ReplaceAll(_search, "oci://", "oci://user:token@"), []string{"hello 2.0.0 from oci://***@fs.internal/kloudkit/", "redis 1.0.0 from oci://***@fs.internal/team/"}, ""},
		"MasksFail": {"oci://fs.internal/team", "echo 'cannot reach oci://user:token@fs.internal/team' >&2; exit 1", nil, "cannot reach oci://***@fs.internal/team"},
		"NoStores":  {"", "echo 'pixi ran' >&2; exit 1", nil, ErrNoStores.Error()},
		"BadOutput": {"oci://fs.internal/team", "echo '['", nil, "cannot parse the store search"},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			testutil.UseEnvFixture(t)
			t.Setenv("WS_FEATURES_STORES", c.stores)
			testutil.FakeCommand(t, "pixi", c.pixi)

			found, err := StoreFeatures()
			if c.err != "" {
				assert.ErrorContains(t, err, c.err)
				return
			}

			assert.NilError(t, err)
			var got []string
			for _, f := range found {
				assert.Equal(t, f.Source, SourceStore)
				got = append(got, f.Name+" "+f.Description)
			}
			assert.DeepEqual(t, got, c.want)
		})
	}
}

func TestInstallFromStore(t *testing.T) {
	playbook := func(home, name string) string {
		return filepath.Join(home, "envs", "ws-feature-"+name, "share", "workspace", "features.d", name+".yaml")
	}

	cases := map[string]struct {
		pixi      string
		installed bool
		err       string
	}{
		"Installs":  {`[ "$*" = "global install --environment ws-feature-redis ws-feature-redis" ] && mkdir -p "$(dirname "$PLAYBOOK")" && touch "$PLAYBOOK"`, false, ""},
		"Reuses":    {"exit 1", true, ""},
		"StoreFail": {"exit 1", false, "installing [ws-feature-redis] from the feature stores failed"},
	}

	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("PIXI_HOME", home)
			t.Setenv("PLAYBOOK", playbook(home, "redis"))
			testutil.FakeCommand(t, "pixi", c.pixi)

			if c.installed {
				assert.NilError(t, os.MkdirAll(filepath.Dir(playbook(home, "redis")), 0o755))
				assert.NilError(t, os.WriteFile(playbook(home, "redis"), nil, 0o644))
			}

			path, err := InstallFromStore("redis")
			if c.err != "" {
				assert.ErrorContains(t, err, c.err)
				return
			}

			assert.NilError(t, err)
			assert.Equal(t, path, playbook(home, "redis"))
		})
	}
}
