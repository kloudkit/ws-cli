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
	cli.String("output", "", "Write output to file instead of stdout"),
	cli.String("mode", "", "File permissions (e.g., 0o600, 384), only when --output is used"),
	cli.Force("Overwrite existing files"),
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
	Use:   "encrypt <plaintext|->",
	Since: "0.2.0",
	Short: "Encrypt a plaintext value",
	Long:  "Encrypt a value under the master key. Reads the plaintext from the argument or stdin (-); writes the ciphertext to stdout, or a file with --output.",
	Guide: encryptGuide,
	Flags: slices.Concat(cli.Flags{cli.Master("Master key or path to key file")}, outputFlags),
	Raw:   true,
	Result: func(ctx *cli.Context) (cli.Result, error) {
		return transform(ctx, "\n", "Encrypted Value", "Secret encrypted", func(input string, key []byte) (string, error) {
			encrypted, err := internalSecrets.Encrypt([]byte(strings.TrimSpace(input)), key)
			if err != nil {
				return "", fmt.Errorf("encryption failed: %w", err)
			}

			return encrypted, nil
		})
	},
}

var decryptCmd = cli.Command{
	Use:   "decrypt <encrypted|->",
	Since: "0.2.0",
	Short: "Decrypt an encrypted value",
	Long:  "Decrypt a value produced by encrypt, under the master key. Reads from the argument or stdin (-); writes the plaintext to stdout, or a file with --output.",
	Flags: slices.Concat(cli.Flags{cli.Master("Master key or path to key file")}, outputFlags),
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
	Short:      "Generate a cryptographically secure master key",
	Long:       "Generate a random master key, printed base64-encoded, for encrypt, decrypt, and the seed engine. --length sets the byte size (default 32).",
	Flags:      slices.Concat(cli.Flags{cli.Int("length", 32, "Key length in bytes")}, outputFlags),
	Raw:        true,
	Result: func(ctx *cli.Context) (cli.Result, error) {
		length := ctx.Int("length")
		if length <= 0 {
			return cli.Result{}, cli.Usagef("invalid key length")
		}

		key := make([]byte, length)
		rand.Read(key)

		return deliverKey(ctx, base64.StdEncoding.EncodeToString(key), "Master key written", "Master Key",
			"Store this key securely. You need it to encrypt and decrypt secrets.")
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
	Short:      "Generate a workspace password hash for authentication",
	Long:       "Prompt for a password and print its hash for the workspace server login (WS_AUTH_PASSWORD). Store the hash, never the password.",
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
	Short: "Project the configured master key to its conventional secret path",
	Long:  "Persist WS_SECRETS_MASTER_KEY to /run/secrets/workspace/secrets/master_key so the key outlives the editor's environment scrub. A no-op when the key is unset or the path already holds one.",
	Run: func(ctx *cli.Context) error {
		path, err := internalSecrets.MaterializeMasterKey()
		if err != nil {
			return err
		}

		if path != "" {
			styles.PrintSuccess(ctx.Out(), "Master key projected to "+path)
		}

		return nil
	},
}

var Group = cli.Group{
	Use:   "secrets",
	Since: "0.2.0",
	Short: "Manage encryption and decryption of secrets",
	Long:  "Encrypt and decrypt values under a master key, and generate the keys themselves. Encrypted values are what the seed engine's secrets: map stores and decrypts at boot.",
	Examples: cli.Examples{
		{Note: "Generate a master key", Line: "ws-cli secrets new-key"},
		{Note: "Encrypt a value under it", Line: `ws-cli secrets encrypt "s3cr3t" --master ~/.ws/master.key`},
	},
	Commands: []cli.Node{encryptCmd, decryptCmd, newKeyCmd, hashPasswordCmd, materializeCmd},
}
