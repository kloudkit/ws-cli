package features

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
)

func _withPlaybook(t *testing.T, path string) {
	t.Helper()

	original := ansiblePlaybook
	ansiblePlaybook = path

	t.Cleanup(func() { ansiblePlaybook = original })
}

func TestPlaybookCommandIsolatesSharedController(t *testing.T) {
	path := filepath.Join(t.TempDir(), "ansible-playbook")
	assert.NilError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755))
	_withPlaybook(t, path)

	t.Setenv("ANSIBLE_CONFIG", "/tmp/hostile.cfg")
	t.Setenv("ANSIBLE_LIBRARY", "/tmp/hostile")
	t.Setenv("ANSIBLE_VERBOSITY", "2")
	t.Setenv("PYTHONPATH", "/tmp/hostile")
	t.Setenv("PYTHONHOME", "/tmp/hostile")
	t.Setenv("PYTHONUSERBASE", "/tmp/hostile")

	cmd := playbookCommand([]string{"feature.yaml"})

	assert.Equal(t, cmd.Path, path)
	assert.DeepEqual(t, cmd.Args, []string{path, "feature.yaml"})
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_CONFIG=/etc/ansible/ansible.cfg"))
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_COLLECTIONS_PATH="+ansibleCollections))
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_VERBOSITY=2"))
	assert.Assert(t, slices.Contains(cmd.Env, "PYTHONNOUSERSITE=1"))

	for _, entry := range []string{
		"ANSIBLE_CONFIG=/tmp/hostile.cfg",
		"ANSIBLE_LIBRARY=/tmp/hostile",
		"PYTHONPATH=/tmp/hostile",
		"PYTHONHOME=/tmp/hostile",
		"PYTHONUSERBASE=/tmp/hostile",
	} {
		assert.Assert(t, !slices.Contains(cmd.Env, entry), entry)
	}
}

func TestPlaybookCommandFallsBackToPath(t *testing.T) {
	_withPlaybook(t, filepath.Join(t.TempDir(), "missing"))

	t.Setenv("ANSIBLE_LIBRARY", "/tmp/library")

	cmd := playbookCommand([]string{"feature.yaml"})

	assert.DeepEqual(t, cmd.Args, []string{"ansible-playbook", "feature.yaml"})
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_LIBRARY=/tmp/library"))
	assert.Assert(t, !slices.Contains(cmd.Env, "ANSIBLE_COLLECTIONS_PATH="+ansibleCollections))
}
