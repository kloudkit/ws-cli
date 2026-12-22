package editor

import (
	"bufio"
	"cmp"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/config"
	editoripc "github.com/kloudkit/ws-cli/internals/editor"
	wsio "github.com/kloudkit/ws-cli/internals/io"
	"github.com/kloudkit/ws-cli/internals/styles"
	"github.com/kloudkit/ws-cli/internals/tempfile"
	"golang.org/x/term"
)

var (
	errDownloadsDisabled = errors.New("file downloads are disabled in this workspace (WS_EDITOR_FILE_DOWNLOADS_DISABLE)")
	errNotDownloaded     = errors.New("the download was cancelled or timed out in the editor")
)

var isTerminal = func(r io.Reader) bool {
	file, ok := r.(*os.File)
	return ok && term.IsTerminal(int(file.Fd()))
}

var ReapArgs = []string{"editor", "reap-download"}

var reapLater = func(zip string) error {
	return tempfile.Detach(append(slices.Clone(ReapArgs), zip)...)
}

var downloadCmd = cli.Command{
	Use:   "download <path>",
	Since: "0.6.1",
	Short: "Download a file to your computer",
	Long:  "Ask the running editor window to download a file of any size to your computer through the browser. The editor asks first, naming the file with its full path and size; once you click Download it returns at once and the transfer shows in the browser's download bar. A folder is zipped first, as <folder>.zip (or --name) in its own temp folder, and the zip is downloaded; --zip zips without asking, a terminal is asked, and without either the folder is refused. The zip is deleted at once when the download does not start, and soon after it does, once the editor has opened it. Fails when file downloads are disabled (WS_EDITOR_FILE_DOWNLOADS_DISABLE), when the path is neither a regular file nor a folder, or when the prompt is cancelled or times out. Blocked over SSH.",
	Flags: cli.Flags{
		cli.Bool("zip", "Zip a folder into the temp directory without asking, then download the zip"),
		cli.String("name", "", "File name for a folder's zip (default <folder>.zip; .zip added when missing)"),
	},
	Raw: true,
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
			return cli.Result{}, cli.Usagef("not a folder: --name only applies to folders")
		}

		return sendDownload(ctx, path, path)
	},
}

var reapCmd = cli.Command{
	Use:    "reap-download <zip>",
	Since:  "0.6.1",
	Short:  "Delete a downloaded zip once the editor has it open",
	Long:   "Started detached by download once the editor accepts a zip: waits until another process has the zip open, then deletes it, and deletes it anyway after a minute. Refuses any path that is not a file in a ws-cli download folder of this user directly in the temp directory.",
	Hidden: true,
	Run:    func(ctx *cli.Context) error { return tempfile.Download.Reap(ctx.Arg(0), time.Minute) },
}

func downloadFolder(ctx *cli.Context, folder string) (cli.Result, error) {
	name, ask := filepath.Base(folder), !ctx.Bool("zip")
	zipName := cmp.Or(ctx.String("name"), name)
	if !strings.EqualFold(filepath.Ext(zipName), ".zip") {
		zipName += ".zip"
	}

	if ask && !isTerminal(ctx.In()) {
		styles.PrintWarning(ctx.Err(), fmt.Sprintf("%s is a folder; pass --zip to zip it and download the zip", folder))
		return cli.Result{}, cli.Exit(1)
	}

	if ask && !confirm(ctx, fmt.Sprintf("Zip %s into %s and download it? [y/N] ", name, zipName)) {
		return cli.Result{}, cli.Exit(1)
	}

	file, err := tempfile.Download.Create(zipName)
	if err != nil {
		return cli.Result{}, fmt.Errorf("cannot create a zip for %s: %w", folder, err)
	}

	zipped := file.Name()
	release := tempfile.Download.Trap(zipped)
	defer release()

	err = wsio.ZipFolder(file, folder, zipped, func(path string) {
		styles.PrintWarning(ctx.Err(), fmt.Sprintf("skipped %s: not a regular file, folder or link", path))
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
		styles.PrintWarning(ctx.Err(), fmt.Sprintf("cannot start the cleanup of %s (%v); it is swept by the next download run after an hour", zipped, err))
	}

	return result, nil
}

func sendDownload(ctx *cli.Context, window, path string) (cli.Result, error) {
	styles.PrintMuted(ctx.Err(), "Waiting for you to confirm the download in the editor…")

	answer, err := editoripc.Download(window, path)
	if err == nil && !answer.Downloaded {
		err = errNotDownloaded
	}

	return cli.Result{Raw: cli.JSON(answer), Data: answer, Text: func(out io.Writer) {
		styles.PrintSuccess(out, "Download started", styles.Pair{Key: "Path", Value: path})
	}}, err
}

func confirm(ctx *cli.Context, question string) bool {
	fmt.Fprint(ctx.Err(), question)

	answer, _ := bufio.NewReader(ctx.In()).ReadString('\n')

	return slices.Contains([]string{"y", "yes"}, strings.ToLower(strings.TrimSpace(answer)))
}
