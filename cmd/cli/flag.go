package cli

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

type Flag struct {
	name, short, usage string
	value              any
	bare               string
	forAgents          bool
	oneOf              []string
	complete           func(*Context) []string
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

func (f Flag) Letter(short string) Flag {
	f.short = short
	return f
}

func (f Flag) Bare(value string) Flag {
	f.bare = value
	return f
}

func (f Flag) ForAgents() Flag {
	f.forAgents = true
	return f
}

func (f Flag) OneOf(values ...string) Flag {
	f.oneOf = values
	f.usage += " (" + strings.Join(values, ", ") + ")"

	return f.Suggest(func(*Context) []string { return values })
}

func (f Flag) Suggest(values func(*Context) []string) Flag {
	f.complete = values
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

func (fs Flags) register(cmd *cobra.Command) {
	set := cmd.Flags()

	for _, f := range fs {
		switch value := f.value.(type) {
		case bool:
			set.BoolP(f.name, f.short, value, f.usage)
		case string:
			set.StringP(f.name, f.short, value, f.usage)
		case int:
			set.IntP(f.name, f.short, value, f.usage)
		case time.Duration:
			set.DurationP(f.name, f.short, value, f.usage)
		case []string:
			set.StringSliceP(f.name, f.short, value, f.usage)
		case map[string]string:
			set.StringToStringP(f.name, f.short, value, f.usage)
		default:
			panic(fmt.Sprintf("flag --%s has the unsupported type %T", f.name, value))
		}

		set.Lookup(f.name).NoOptDefVal = noValue(set.Lookup(f.name), f.bare)

		if f.complete != nil {
			_ = cmd.RegisterFlagCompletionFunc(f.name, suggest(f.complete))
		}
	}
}

func noValue(flag *pflag.Flag, bare string) string {
	if bare != "" {
		return bare
	}

	return flag.NoOptDefVal
}
