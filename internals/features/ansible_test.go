package features

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"gotest.tools/v3/assert"
)

func _withController(t *testing.T, playbook, python string) {
	t.Helper()

	originalPlaybook, originalPython := ansiblePlaybook, ansiblePython
	ansiblePlaybook, ansiblePython = playbook, python

	t.Cleanup(func() { ansiblePlaybook, ansiblePython = originalPlaybook, originalPython })
}

func _executable(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	assert.NilError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755))

	return path
}

func TestPlaybookCommandIsolatesSharedController(t *testing.T) {
	path := _executable(t, "ansible-playbook")
	python := _executable(t, "python3")
	_withController(t, path, python)

	t.Setenv("ANSIBLE_CONFIG", "/tmp/hostile.cfg")
	t.Setenv("ANSIBLE_LIBRARY", "/tmp/hostile")
	t.Setenv("ANSIBLE_VERBOSITY", "2")
	t.Setenv("PYTHONPATH", "/tmp/hostile")
	t.Setenv("PYTHONHOME", "/tmp/hostile")

	cmd := playbookCommand([]string{"feature.yaml"})

	assert.DeepEqual(t, cmd.Args, []string{python, "-s", path, "feature.yaml"})
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_CONFIG=/etc/ansible/ansible.cfg"))
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_COLLECTIONS_PATH="+ansibleCollections))
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_VERBOSITY=2"))

	for _, entry := range []string{
		"ANSIBLE_CONFIG=/tmp/hostile.cfg",
		"ANSIBLE_LIBRARY=/tmp/hostile",
		"PYTHONPATH=/tmp/hostile",
		"PYTHONHOME=/tmp/hostile",
	} {
		assert.Assert(t, !slices.Contains(cmd.Env, entry), entry)
	}
}

func TestPlaybookCommandFallsBackToPath(t *testing.T) {
	_withController(t, filepath.Join(t.TempDir(), "missing"), _executable(t, "python3"))

	t.Setenv("ANSIBLE_LIBRARY", "/tmp/library")

	cmd := playbookCommand([]string{"feature.yaml"})

	assert.DeepEqual(t, cmd.Args, []string{"ansible-playbook", "feature.yaml"})
	assert.Assert(t, slices.Contains(cmd.Env, "ANSIBLE_LIBRARY=/tmp/library"))
	assert.Assert(t, !slices.Contains(cmd.Env, "ANSIBLE_COLLECTIONS_PATH="+ansibleCollections))
}

func TestPlaybookCommandFallsBackWithoutSharedPython(t *testing.T) {
	_withController(t, _executable(t, "ansible-playbook"), filepath.Join(t.TempDir(), "missing"))

	cmd := playbookCommand([]string{"feature.yaml"})

	assert.DeepEqual(t, cmd.Args, []string{"ansible-playbook", "feature.yaml"})
}
