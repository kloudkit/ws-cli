package cmd_test

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/kloudkit/ws-cli/cmd"
	"github.com/kloudkit/ws-cli/internals/config"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"gotest.tools/v3/assert"
)

var (
	quotedCall  = regexp.MustCompile("[`\"'](ws-cli [^`\"']+)")
	bareCall    = regexp.MustCompile(`ws-cli [a-z-]+ [a-z-]+`)
	settingName = regexp.MustCompile(`\bWS_[A-Z][A-Z0-9_]*[A-Z0-9]\b`)
)

func eachCommand(visit func(c *cobra.Command)) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		visit(c)
		for _, child := range c.Commands() {
			walk(child)
		}
	}

	walk(cmd.RootCmd())
}

func helpTexts(c *cobra.Command) []string {
	texts := []string{c.Short, c.Long, c.Example, c.Annotations["guide"]}
	c.LocalFlags().VisitAll(func(f *pflag.Flag) { texts = append(texts, f.Usage) })

	return texts
}

func sourceLiterals(t *testing.T) map[string][]string {
	t.Helper()

	literals := map[string][]string{}
	for _, root := range []string{".", filepath.Join("..", "internals")} {
		assert.NilError(t, filepath.WalkDir(root, func(path string, _ fs.DirEntry, err error) error {
			if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}

			file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				return err
			}

			ast.Inspect(file, func(node ast.Node) bool {
				if literal, ok := node.(*ast.BasicLit); ok && literal.Kind == token.STRING {
					text, _ := strconv.Unquote(literal.Value)
					literals[path] = append(literals[path], text)
				}

				return true
			})

			return nil
		}))
	}

	return literals
}

func shellWords(line string) []string {
	var (
		words []string
		word  strings.Builder
		quote rune
		open  bool
	)

	flush := func() {
		if open {
			words = append(words, word.String())
		}
		word.Reset()
		open = false
	}

	for i, r := range line {
		switch {
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(r)
		case r == '\'' || r == '"':
			quote, open = r, true
		case strings.ContainsRune("|;&)\n", r), r == '>' && !strings.Contains(word.String(), "<"), r == '<' && strings.HasPrefix(line[i:], "< "):
			flush()
			return words
		case r == ' ':
			flush()
		default:
			word.WriteRune(r)
			open = true
		}
	}

	flush()

	return words
}

func resolveCall(t *testing.T, where, call string, complete bool) {
	t.Helper()

	words := shellWords(call)[1:]
	found, rest, err := cmd.RootCmd().Find(words)
	assert.NilError(t, err, "%s names %q", where, call)

	if len(words) == 0 {
		return
	}

	assert.Assert(t, found.HasParent(), "%s names %q, which is no command", where, call)

	err = found.ParseFlags(rest)
	if errors.Is(err, pflag.ErrHelp) {
		return
	}
	assert.NilError(t, err, "%s names %q", where, call)

	args := found.Flags().Args()
	if found.HasSubCommands() {
		assert.Equal(t, len(args), 0, "%s names %q, which is no command", where, call)
		return
	}

	if complete {
		assert.NilError(t, found.ValidateArgs(args), "%s names %q", where, call)
		assert.NilError(t, found.ValidateFlagGroups(), "%s names %q", where, call)
	}
}

func TestEveryCommandNamedInTextExists(t *testing.T) {
	testutil.UseEnvFixture(t)

	eachCommand(func(c *cobra.Command) {
		for line := range strings.Lines(c.Example) {
			if strings.HasPrefix(line, "#") {
				continue
			}

			calls := strings.Split(line, "ws-cli ")[1:]
			assert.Assert(t, strings.TrimSpace(line) == "" || len(calls) > 0, "the example %q of %q runs no ws-cli command", line, c.CommandPath())

			for _, call := range calls {
				resolveCall(t, c.CommandPath(), "ws-cli "+call, true)
			}
		}
	})

	eachCommand(func(c *cobra.Command) {
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			for _, call := range bareCall.FindAllString(f.Usage, -1) {
				found, _, err := cmd.RootCmd().Find(strings.Fields(call)[1:])
				assert.NilError(t, err, "--%s of %q", f.Name, c.CommandPath())
				assert.Assert(t, !found.HasSubCommands(), "--%s of %q names %q, which is no command", f.Name, c.CommandPath(), call)
			}
		})
	})

	eachCommand(func(c *cobra.Command) {
		where := "the guide of " + c.CommandPath()

		for i, block := range strings.Split(c.Annotations["guide"], "```") {
			for line := range strings.Lines(block) {
				switch {
				case i%2 == 0:
					for _, match := range quotedCall.FindAllStringSubmatch(line, -1) {
						resolveCall(t, where, match[1], false)
					}
				case strings.HasPrefix(block, "sh\n"):
					for _, call := range strings.Split(line, "ws-cli ")[1:] {
						resolveCall(t, where, "ws-cli "+call, true)
					}
				}
			}
		}
	})

	for path, literals := range sourceLiterals(t) {
		for _, text := range literals {
			for _, match := range quotedCall.FindAllStringSubmatch(text, -1) {
				resolveCall(t, path, match[1], false)
			}

			if strings.HasPrefix(text, "ws-cli ") && text != "ws-cli pid %d" {
				resolveCall(t, path, text, !strings.HasSuffix(text, " "))
			}

			assert.Assert(t, !regexp.MustCompile("[`\"' ]ws (editor|feature|template|info|serve|secrets|config|show) ").MatchString(" "+text), "%s: write ws-cli, not ws: %q", path, text)
		}
	}
}

func TestEverySettingNamedInHelpIsDeclared(t *testing.T) {
	testutil.UseEnvFixture(t)

	reference, err := config.LoadEnvReference()
	assert.NilError(t, err)

	eachCommand(func(c *cobra.Command) {
		for _, text := range helpTexts(c) {
			for _, name := range settingName.FindAllString(text, -1) {
				_, declared := reference.Properties[name]
				assert.Assert(t, declared, "%q names the undeclared setting %s", c.CommandPath(), name)
			}
		}
	})
}

func TestSilentExitWritesNothingToATerminal(t *testing.T) {
	ws := installWorkspace(t)

	terminal := testutil.StartInTerminal(t, ws.command("config", "get", "editor.file_downloads_disable", "--as", "bool"))
	code, took := terminal.Wait()

	assert.Equal(t, code, 1)
	assert.Equal(t, terminal.Screen(), "")
	assert.Assert(t, took.Seconds() < 2, took)
}
