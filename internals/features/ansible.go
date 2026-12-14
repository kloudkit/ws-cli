package features

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const ansibleCollections = "/usr/share/ansible/collections"

var (
	ansiblePlaybook = "/usr/local/bin/ansible-playbook"
	ansiblePython   = "/usr/local/bin/python3"
)

func isolatedEnviron() []string {
	environ := make([]string, 0, len(os.Environ()))

	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")

		if (strings.HasPrefix(key, "ANSIBLE_") && key != "ANSIBLE_VERBOSITY") || slices.Contains([]string{"PYTHONPATH", "PYTHONHOME"}, key) {
			continue
		}

		environ = append(environ, entry)
	}

	return environ
}

func sharedController() bool {
	for _, path := range []string{ansiblePlaybook, ansiblePython} {
		if _, err := os.Stat(path); err != nil {
			return false
		}
	}

	return true
}

func playbookCommand(args []string) *exec.Cmd {
	if !sharedController() {
		// Images that install Ansible per user ship ansible-playbook on PATH only.
		cmd := exec.Command("ansible-playbook", args...)
		cmd.Env = os.Environ()

		return cmd
	}

	// -s keeps the user site out of the controller only; the modules it starts still use it.
	cmd := exec.Command(ansiblePython, append([]string{"-s", ansiblePlaybook}, args...)...)
	cmd.Env = append(isolatedEnviron(),
		"ANSIBLE_CONFIG=/etc/ansible/ansible.cfg",
		"ANSIBLE_COLLECTIONS_PATH="+ansibleCollections,
	)

	return cmd
}

func RunPlaybook(featurePath string, vars map[string]any) error {
	args := []string{featurePath}

	if len(vars) > 0 {
		extraVars := make([]string, 0, len(vars))
		for _, key := range slices.Sorted(maps.Keys(vars)) {
			extraVars = append(extraVars, fmt.Sprintf("%s=%v", key, vars[key]))
		}
		args = append(args, "--extra-vars", strings.Join(extraVars, " "))
	}

	cmd := playbookCommand(args)
	cmd.Env = append(cmd.Env,
		"ANSIBLE_DISPLAY_OK_HOSTS=0",
		"ANSIBLE_DISPLAY_FAILED_STDERR=0",
		"ANSIBLE_DISPLAY_SKIPPED_HOSTS=0",
		"ANSIBLE_SHOW_CUSTOM_STATS=0",
		"ANSIBLE_STDOUT_CALLBACK=community.general.unixy",
	)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	return cmd.Run()
}
