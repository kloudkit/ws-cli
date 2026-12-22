package cmd_test

import (
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gotest.tools/v3/assert"
)

var (
	sentenceEnd = regexp.MustCompile(`[.:?!]\s+|\n+`)
	argument    = regexp.MustCompile(`^(<[a-z-]+>|\[[a-z-]+(\.\.\.)?\]|\[--|command\.\.\.\])$`)
	codeBlock   = regexp.MustCompile("(?s)```.*?```")
	weakVerbs   = []string{"Display", "Retrieve", "Manage", "Interact"}
	filler      = regexp.MustCompile(`(?i)—|–| - |;|\be\.g\.|\bi\.e\.|\b(we|our|us|please|simply|just|failed to)\b`)
	twoMeanings = []string{"name"}
	shorthands  = map[string]string{"help": "h", "follow": "f", "force": "f", "version": "v"}
)

const sentenceWords = 25

func capitalized(text string) bool {
	first, _ := utf8.DecodeRuneInString(strings.TrimPrefix(text, "⚡ "))
	return unicode.IsUpper(first)
}

func checkProse(t *testing.T, where, text string) {
	t.Helper()

	if found := filler.FindString(text); found != "" {
		t.Errorf("%s uses %q: %q", where, found, text)
	}

	for _, sentence := range sentenceEnd.Split(text, -1) {
		if count := len(strings.Fields(sentence)); count > sentenceWords {
			t.Errorf("%s has a sentence of %d words: %q", where, count, sentence)
		}
	}
}

func checkLabel(t *testing.T, where, text string, limit int) {
	t.Helper()
	checkProse(t, where, text)

	if !capitalized(text) || strings.HasSuffix(text, ".") || utf8.RuneCountInString(text) > limit {
		t.Errorf("%s needs a capital first letter, no period and at most %d characters: %q", where, limit, text)
	}
}

func TestHelpFollowsTheStyle(t *testing.T) {
	flags := map[string]string{}

	eachCommand(func(c *cobra.Command) {
		where := c.CommandPath()

		checkLabel(t, where+" (short)", c.Short, 60)
		if slices.Contains(weakVerbs, strings.Fields(c.Short)[0]) {
			t.Errorf("%s starts with a weak verb: %q", where, c.Short)
		}

		checkProse(t, where+" (long)", c.Long)
		if !capitalized(c.Long) || !strings.HasSuffix(c.Long, ".") {
			t.Errorf("%s needs full sentences in its description: %q", where, c.Long)
		}

		for _, word := range strings.Fields(c.Use)[1:] {
			if !argument.MatchString(word) {
				t.Errorf("%s has the argument %q: write <name>, [name] or [name...]", where, word)
			}
		}

		for line := range strings.Lines(c.Example) {
			if note, found := strings.CutPrefix(strings.TrimSpace(line), "# "); found {
				checkLabel(t, where+" (example)", note, 60)
			}
		}

		for line := range strings.Lines(codeBlock.ReplaceAllString(c.Annotations["guide"], "")) {
			if !strings.HasPrefix(line, "|") {
				checkProse(t, where+" (guide)", line)
			}
		}

		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			if f.Name == "help" {
				return
			}

			checkLabel(t, where+" --"+f.Name, f.Usage, 100)
			if strings.Contains(f.Usage, "`") {
				t.Errorf("%s --%s: help prints the backticks of a flag as they are: %q", where, f.Name, f.Usage)
			}

			if before, known := flags[f.Name]; known && before != f.Usage && !slices.Contains(twoMeanings, f.Name) {
				t.Errorf("--%s has two texts: %q and %q", f.Name, before, f.Usage)
			}
			flags[f.Name] = f.Usage
		})
	})
}

func TestMessagesFollowTheStyle(t *testing.T) {
	for path, literals := range sourceLiterals(t) {
		for _, text := range literals {
			if strings.Contains(text, " — ") || strings.Contains(text, "failed to ") && !strings.Contains(text, "seed entr") {
				t.Errorf("%s: write \"cannot …\" and no dashes: %q", path, text)
			}
		}
	}
}

func TestOnlyTheAgreedFlagsHaveAShorthand(t *testing.T) {
	eachCommand(func(c *cobra.Command) {
		c.InitDefaultHelpFlag()
		c.InitDefaultVersionFlag()

		c.Flags().VisitAll(func(f *pflag.Flag) {
			assert.Equal(t, f.Shorthand, shorthands[f.Name], "%s --%s", c.CommandPath(), f.Name)
		})
	})
}
