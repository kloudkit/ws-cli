package secrets

import (
	"crypto/rand"
	_ "embed"
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	internalIO "github.com/kloudkit/ws-cli/internals/io"
	"github.com/kloudkit/ws-cli/internals/prompt"
	internalSecrets "github.com/kloudkit/ws-cli/internals/secrets"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/kloudkit/ws-cli/internals/terminal"
)

var outputFlags = cli.Flags{
	cli.String("output", "", "Write the result to this file"),
	cli.String("mode", "", "Permissions of the --output file, such as 0o600"),
	cli.Force,
}

type product struct {
	Value  string `json:"value,omitzero"`
	Output string `json:"output,omitzero"`
}

func deliver(ctx *cli.Context, value, end, done string, text func(io.Writer)) (cli.Result, error) {
	file := ctx.String("output")
	if file == "" {
		return cli.Result{Raw: value + end, Data: product{Value: value}, Text: text}, nil
	}

	if _, err := internalIO.ParseFileMode(ctx.String("mode")); err != nil {
		return cli.Result{}, cli.Usage(err)
	}

	write := func(force bool) error {
		return internalIO.WriteSecureFile(file, []byte(value+"\n"), ctx.String("mode"), force)
	}

	if err := ctx.Overwrite(write); err != nil {
		return cli.Result{}, err
	}

	return cli.Result{Data: product{Output: file}, Text: func(out io.Writer) {
		styles.PrintSuccess(out, done, styles.Pair{Key: "Output", Value: file})
	}}, nil
}

func deliverKey(ctx *cli.Context, value, done, title, hint string) (cli.Result, error) {
	return deliver(ctx, value, "\n", done, func(out io.Writer) {
		styles.PrintTitle(out, title)
		styles.PrintText(out, value)
		fmt.Fprintln(out)
		styles.PrintMuted(out, hint)
	})
}

func transform(ctx *cli.Context, end, title, done string, apply func(input string, key []byte) (string, error)) (cli.Result, error) {
	key, err := internalSecrets.ResolveMasterKey(ctx.String("master"))
	if err != nil {
		return cli.Result{}, err
	}

	input, err := internalIO.ReadInput(ctx.Arg(0), ctx.In())
	if err != nil {
		return cli.Result{}, err
	}

	value, err := apply(input, key)
	if err != nil {
		return cli.Result{}, err
	}

	return deliver(ctx, value, end, done, func(out io.Writer) {
		styles.PrintTitle(out, title)
		styles.PrintKeyValues(out, styles.Pair{Key: "Value", Value: value})
	})
}

//go:embed encrypt.md
var encryptGuide string

var encryptCmd = cli.Command{
	Use:   "encrypt <value>",
	Since: "0.2.0",
	Short: "Encrypt a value",
	Long:  "Encrypt a value under the master key and print the result. Pass `-` to read the value from stdin.",
	Guide: encryptGuide,
	Flags: slices.Concat(cli.Flags{cli.Master}, outputFlags),
	Raw:   true,
	Result: func(ctx *cli.Context) (cli.Result, error) {
		return transform(ctx, "\n", "Encrypted Value", "Secret encrypted", func(input string, key []byte) (string, error) {
			encrypted, err := internalSecrets.Encrypt([]byte(strings.TrimSpace(input)), key)
			if err != nil {
				return "", fmt.Errorf("cannot encrypt the value: %w", err)
			}

			return encrypted, nil
		})
	},
}

var decryptCmd = cli.Command{
	Use:   "decrypt <value>",
	Since: "0.2.0",
	Short: "Decrypt a value",
	Long:  "Decrypt a value from `ws-cli secrets encrypt` and print the secret. Pass `-` to read the value from stdin.",
	Flags: slices.Concat(cli.Flags{cli.Master}, outputFlags),
	Raw:   true,
	Result: func(ctx *cli.Context) (cli.Result, error) {
		return transform(ctx, "", "Decrypted Value", "Secret decrypted", func(input string, key []byte) (string, error) {
			decrypted, err := internalSecrets.Decrypt(internalSecrets.NormalizeEncrypted(input), key)
			return string(decrypted), err
		})
	},
}

var newKeyCmd = cli.Command{
	Use:        "new-key",
	Since:      "0.8.0",
	SuggestFor: []string{"generate"},
	Short:      "Create a master key",
	Long:       "Create a random master key and print it in base64. Store it safely, because you need it to decrypt what you encrypt with it.",
	Flags:      slices.Concat(cli.Flags{cli.Int("length", 32, "Length of the key in bytes")}, outputFlags),
	Raw:        true,
	Result: func(ctx *cli.Context) (cli.Result, error) {
		length := ctx.Int("length")
		if length <= 0 {
			return cli.Result{}, cli.Usagef("--length must be positive")
		}

		key := make([]byte, length)
		rand.Read(key)

		return deliverKey(ctx, base64.StdEncoding.EncodeToString(key), "Master key written", "Master Key",
			"Store this key safely. You need it to decrypt what you encrypt with it.")
	},
}

func readPassword(ctx *cli.Context) (string, error) {
	switch {
	case ctx.MayAsk():
		return prompt.NewPassword()
	case ctx.In() == os.Stdin && terminal.Is(os.Stdin):
		return "", cli.Usagef("pipe the password on stdin")
	}

	return internalIO.ReadPassword(ctx.In())
}

var hashPasswordCmd = cli.Command{
	Use:        "hash-password",
	Since:      "0.8.0",
	SuggestFor: []string{"generate"},
	Short:      "Hash a password for the workspace sign-in",
	Long:       "Hash a password for `WS_AUTH_PASSWORD`. The command asks for the password in a terminal, and reads it from stdin in a script. Store the hash, never the password.",
	Flags:      outputFlags,
	Raw:        true,
	Result: func(ctx *cli.Context) (cli.Result, error) {
		password, err := readPassword(ctx)
		if err != nil {
			return cli.Result{}, err
		}

		hash, err := internalSecrets.HashPasswordForWorkspace(password)
		if err != nil {
			return cli.Result{}, err
		}

		return deliverKey(ctx, hash, "Password hash written", "Workspace Password Hash", "Set WS_AUTH_PASSWORD to this hash.")
	},
}

var materializeCmd = cli.Command{
	Use:   "materialize",
	Since: "0.5.0",
	Short: "Write the master key to its secret file",
	Long:  "Write the key in `WS_SECRETS_MASTER_KEY` to `/run/secrets/workspace/secrets/master_key`. The startup scripts run it, because the editor hides the variable from its terminals. It changes nothing when the file exists.",
	Run: func(ctx *cli.Context) error {
		path, err := internalSecrets.MaterializeMasterKey()
		if err != nil {
			return err
		}

		if path != "" {
			styles.PrintSuccess(ctx.Out(), "Master key written to "+path)
		}

		return nil
	},
}

var Group = cli.Group{
	Use:   "secrets",
	Since: "0.2.0",
	Short: "Encrypt and decrypt secrets",
	Long:  "Encrypt values under a master key, decrypt them, and create the key. A seed decrypts them again when a container starts.",
	Examples: cli.Examples{
		{Note: "Create a master key", Line: "ws-cli secrets new-key --output ~/.ws/master.key"},
		{Note: "Encrypt a value with it", Line: `ws-cli secrets encrypt "s3cr3t" --master ~/.ws/master.key`},
	},
	Commands: []cli.Node{encryptCmd, decryptCmd, newKeyCmd, hashPasswordCmd, materializeCmd},
}
