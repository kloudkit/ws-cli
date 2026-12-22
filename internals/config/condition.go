package config

import (
	"fmt"
	"regexp"
	"strings"
)

var conditionPattern = regexp.MustCompile(`^!?[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$`)

func Holds(conditions []string) (bool, error) {
	settings := Load()

	for _, condition := range conditions {
		if !conditionPattern.MatchString(condition) {
			return false, fmt.Errorf("malformed term %q (want [!]<group>.<prop>)", condition)
		}

		key, negated := strings.CutPrefix(condition, "!")

		prop, declared, err := settings.Property(key)
		if err != nil {
			return false, err
		}

		if !declared {
			return false, nil
		}

		value, err := settings.String(key)
		if err != nil {
			return false, nil
		}

		truth := value != ""
		if truth && prop.Type == "boolean" {
			if truth, err = ParseBool(value); err != nil {
				return false, nil
			}
		}

		if truth == negated {
			return false, nil
		}
	}

	return true, nil
}
