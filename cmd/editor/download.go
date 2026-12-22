package editor

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	editoripc "github.com/kloudkit/ws-cli/internals/editor"
	wsio "github.com/kloudkit/ws-cli/internals/io"
	"github.com/kloudkit/ws-cli/internals/prompt"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/kloudkit/ws-cli/internals/tempfile"
)

var (
	errDownloadsDisabled = errors.New("file downloads are disabled in this workspace (WS_EDITOR_FILE_DOWNLOADS_DISABLE)")
	errNotDownloaded     = errors.New("the download was cancelled or timed out in the editor")
)

var ReapArgs = []string{"editor", "reap-download"}

var reapLater = func(zip string) error {
	return tempfile.Detach(append(slices.Clone(ReapArgs), zip)...)
}

var downloadCmd = cli.Command{
	Use:   "download <path>",
	Since: "0.6.1",
	Short: "Download a file or folder to your computer",
	Long:  "Download a file of any size to your computer through the browser. The editor asks you to confirm first. A folder is zipped into the temp folder, and the zip is deleted after the download. In a script, pass `--zip` to agree to that. The command fails when `WS_EDITOR_FILE_DOWNLOADS_DISABLE` is set, or when you cancel.",
	Flags: cli.Flags{
		cli.Bool("zip", "Zip a folder without asking"),
		cli.String("name", "", "Name of the zip (default <folder>.zip)"),
	},
	Result: func(ctx *cli.Context) (cli.Result, error) {
		tempfile.Download.Sweep(time.Hour)

		disabled, err := config.Load().Bool("editor.file_downloads_disable")
		if err != nil {
			return cli.Result{}, err
		}

		if disabled {
			return cli.Result{}, errDownloadsDisabled
		}

		path, info, err := existingPath(ctx.Arg(0))
		if err != nil {
			return cli.Result{}, err
		}

		if info.IsDir() {
			return downloadFolder(ctx, path)
		}

		if !info.Mode().IsRegular() {
			return cli.Result{}, fmt.Errorf("not a regular file: %s", path)
		}

		if ctx.String("name") != "" {
			return cli.Result{}, cli.Usagef("--name needs a folder, because it names the zip")
		}

		return sendDownload(ctx, path, path)
	},
}

var reapCmd = cli.Command{
	Use:    "reap-download <path>",
	Since:  "0.6.1",
	Short:  "Delete a zip after its download",
	Long:   "Delete the zip of a download when the editor has it open, or after one minute. `ws-cli editor download` starts this command. It refuses any path that is not a download of this user.",
	Hidden: true,
	Run:    func(ctx *cli.Context) error { return tempfile.Download.Reap(ctx.Arg(0), time.Minute) },
}

func downloadFolder(ctx *cli.Context, folder string) (cli.Result, error) {
	name := filepath.Base(folder)
	zipName := cmp.Or(ctx.String("name"), name)
	if !strings.EqualFold(filepath.Ext(zipName), ".zip") {
		zipName += ".zip"
	}

	if !ctx.Bool("zip") {
		if !ctx.MayAsk() {
			styles.PrintWarning(ctx.Err(), fmt.Sprintf("%s is a folder: pass --zip to zip it and download the zip", folder))
			return cli.Result{}, cli.Exit(1)
		}

		agreed, err := prompt.Confirm(fmt.Sprintf("Zip %s into %s and download it?", name, zipName))
		if err != nil {
			return cli.Result{}, err
		}

		if !agreed {
			return cli.Result{}, cli.Exit(1)
		}
	}

	file, err := tempfile.Download.Create(zipName)
	if err != nil {
		return cli.Result{}, fmt.Errorf("cannot create a zip for %s: %w", folder, err)
	}

	zipped := file.Name()
	release := tempfile.Download.Trap(zipped)
	defer release()

	err = wsio.ZipFolder(file, folder, zipped, func(path string) {
		styles.PrintWarning(ctx.Err(), fmt.Sprintf("Skipped %s: not a regular file, folder or link", path))
	})
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = tempfile.Download.Touch(zipped)
	}

	if err != nil {
		_ = tempfile.Download.Remove(zipped)
		return cli.Result{}, fmt.Errorf("cannot zip %s: %w", folder, err)
	}

	styles.PrintSuccess(ctx.Err(), fmt.Sprintf("Zipped %s into %s", name, zipped))

	result, err := sendDownload(ctx, folder, zipped)
	if err != nil {
		_ = tempfile.Download.Remove(zipped)
		return result, err
	}

	if err := reapLater(zipped); err != nil {
		styles.PrintWarning(ctx.Err(), fmt.Sprintf("cannot clean up %s: %v. A download after one hour deletes it", zipped, err))
	}

	return result, nil
}

func sendDownload(ctx *cli.Context, window, path string) (cli.Result, error) {
	styles.PrintMuted(ctx.Err(), "Confirm the download in the editor")

	answer, err := editoripc.Download(window, path)
	if err == nil && !answer.Downloaded {
		err = errNotDownloaded
	}

	return cli.Result{Data: answer, Text: func(out io.Writer) {
		styles.PrintSuccess(out, "Download started", styles.Pair{Key: "Path", Value: path})
	}}, err
}
