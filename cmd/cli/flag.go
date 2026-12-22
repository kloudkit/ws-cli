package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type Flag struct {
	name, usage string
	letter      string
	value       any
	bare        string
	forAgents   bool
	oneOf       []string
}

func Bool(name, usage string) Flag { return Flag{name: name, usage: usage, value: false} }

func String(name, value, usage string) Flag { return Flag{name: name, usage: usage, value: value} }

func Int(name string, value int, usage string) Flag {
	return Flag{name: name, usage: usage, value: value}
}

func Duration(name string, value time.Duration, usage string) Flag {
	return Flag{name: name, usage: usage, value: value}
}

func Strings(name string, value []string, usage string) Flag {
	return Flag{name: name, usage: usage, value: value}
}

func Map(name, usage string) Flag {
	return Flag{name: name, usage: usage, value: map[string]string{}}
}

func (f Flag) Setting(key string) Flag {
	settings := config.Load()

	switch f.value.(type) {
	case string:
		f.value, _ = settings.String(key)
	case []string:
		listed, _ := settings.String(key)
		f.value = strings.Fields(listed)
	case int:
		if value, err := settings.Int(key); err == nil {
			f.value = value
		}
	}

	return f
}

func (f Flag) Bare(value string) Flag {
	f.bare = value
	return f
}

func (f Flag) Letter(letter string) Flag {
	f.letter = letter
	return f
}

func (f Flag) ForAgents() Flag {
	f.forAgents = true
	return f
}

func (f Flag) OneOf(values ...string) Flag {
	f.oneOf = values
	f.usage += " (" + strings.Join(values, ", ") + ")"

	return f
}

type Flags []Flag

func (fs Flags) validate(cmd *cobra.Command) error {
	for _, f := range fs {
		value := cmd.Flag(f.name).Value.String()
		if f.oneOf != nil && value != "" && !slices.Contains(f.oneOf, value) {
			return Usagef("invalid --%s value %q (accepted: %s)", f.name, value, strings.Join(f.oneOf, ", "))
		}
	}

	return nil
}

func (fs Flags) register(cmd *cobra.Command, set *pflag.FlagSet) {
	for _, f := range fs {
		switch value := f.value.(type) {
		case bool:
			set.BoolP(f.name, f.letter, value, f.usage)
		case string:
			set.String(f.name, value, f.usage)
		case int:
			set.Int(f.name, value, f.usage)
		case time.Duration:
			set.Duration(f.name, value, f.usage)
		case []string:
			set.StringSlice(f.name, value, f.usage)
		case map[string]string:
			set.StringToString(f.name, value, f.usage)
		default:
			panic(fmt.Sprintf("flag --%s has the unsupported type %T", f.name, value))
		}

		if f.bare != "" {
			set.Lookup(f.name).NoOptDefVal = f.bare
		}

		if f.oneOf != nil {
			_ = cmd.RegisterFlagCompletionFunc(f.name, cobra.FixedCompletions(f.oneOf, cobra.ShellCompDirectiveNoFileComp))
		}
	}
}
