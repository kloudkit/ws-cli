package clip

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/kloudkit/ws-cli/cmd/clitest"
	"github.com/kloudkit/ws-cli/internals/testutil"
	"gotest.tools/v3/assert"
)

func TestPasteWritesClipboard(t *testing.T) {
	testutil.StartIPC(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`"copied text\n"`))
	}))

	out, err := clitest.Run(Group, "", "paste")
	assert.NilError(t, err)
	assert.Equal(t, out, "copied text\n")
}

func TestCopySendsStdin(t *testing.T) {
	var envelope map[string]any
	testutil.StartIPC(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &envelope)
	}))

	_, err := clitest.Run(Group, "from stdin", "copy")
	assert.NilError(t, err)
	assert.Equal(t, envelope["type"], "clipboard")
	assert.Equal(t, envelope["content"], "from stdin")
}

func TestPasteWithoutSocketFails(t *testing.T) {
	t.Setenv("VSCODE_IPC_HOOK_CLI", filepath.Join(t.TempDir(), "absent.sock"))

	_, err := clitest.Run(Group, "", "paste")
	assert.ErrorContains(t, err, "cannot reach the workspace editor")
}
