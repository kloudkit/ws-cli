package features

import (
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
)

var ansiblePlaybook = "/usr/local/bin/ansible-playbook"

func isolatedEnviron() []string {
	return slices.DeleteFunc(os.Environ(), func(entry string) bool {
		key, _, _ := strings.Cut(entry, "=")

		return (strings.HasPrefix(key, "ANSIBLE_") && key != "ANSIBLE_VERBOSITY") || key == "PYTHONPATH" || key == "PYTHONHOME"
	})
}

func playbookCommand(args []string) *exec.Cmd {
	if _, err := os.Stat(ansiblePlaybook); err != nil {
		// Images that install Ansible per user ship ansible-playbook on PATH only.
		cmd := exec.Command("ansible-playbook", args...)
		cmd.Env = os.Environ()

		return cmd
	}

	cmd := exec.Command(ansiblePlaybook, args...)
	cmd.Env = append(isolatedEnviron(), "ANSIBLE_CONFIG=/etc/ansible/ansible.cfg")

	return cmd
}

func RunPlaybook(featurePath string, vars map[string]string) error {
	args := []string{featurePath}

	if len(vars) > 0 {
		extraVars := make([]string, 0, len(vars))
		for _, key := range slices.Sorted(maps.Keys(vars)) {
			extraVars = append(extraVars, key+"="+vars[key])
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
