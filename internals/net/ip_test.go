package net

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/kloudkit/ws-cli/internals/procfs"
	"gotest.tools/v3/assert"
)

func TestDefaultGateway(t *testing.T) {
	was := procfs.Root
	t.Cleanup(func() { procfs.Root = was })
	procfs.Root = t.TempDir()
	assert.NilError(t, os.Mkdir(filepath.Join(procfs.Root, "net"), 0o755))
	routes := procfs.Path("net", "route")

	assert.NilError(t, os.WriteFile(routes, []byte("Iface\tDestination\tGateway\neth0\t0001A8C0\t00000000\neth0\t00000000\t0101A8C0\n"), 0o644))
	ip, err := GetNodeIP()
	assert.NilError(t, err)
	assert.Equal(t, ip, "192.168.1.1")

	assert.NilError(t, os.WriteFile(routes, []byte("Iface\tDestination\tGateway\n"), 0o644))
	_, err = GetNodeIP()
	assert.ErrorContains(t, err, "default gateway not found")
}
