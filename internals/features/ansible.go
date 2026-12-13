package features

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

const ansibleCollections = "/usr/local/share/ansible/collections"

var ansiblePlaybook = "/usr/local/lib/uv/tools/ansible-core/bin/ansible-playbook"

func isolatedEnviron() []string {
	environ := make([]string, 0, len(os.Environ()))

	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")

		if (strings.HasPrefix(key, "ANSIBLE_") && key != "ANSIBLE_VERBOSITY") || slices.Contains([]string{"PYTHONPATH", "PYTHONHOME", "PYTHONUSERBASE"}, key) {
			continue
		}

		environ = append(environ, entry)
	}

	return environ
}

func playbookCommand(args []string) *exec.Cmd {
	if _, err := os.Stat(ansiblePlaybook); err != nil {
		// Images without the shared uv tool layout ship ansible-playbook on PATH only.
		cmd := exec.Command("ansible-playbook", args...)
		cmd.Env = os.Environ()

		return cmd
	}

	cmd := exec.Command(ansiblePlaybook, args...)
	cmd.Env = append(isolatedEnviron(),
		"ANSIBLE_CONFIG=/etc/ansible/ansible.cfg",
		"ANSIBLE_COLLECTIONS_PATH="+ansibleCollections,
		"PYTHONNOUSERSITE=1",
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
