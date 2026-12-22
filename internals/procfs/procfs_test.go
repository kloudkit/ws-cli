package procfs

import (
	"os"
	"path/filepath"
	"testing"

	"gotest.tools/v3/assert"
)

func TestScanSkipsHeaderAndBlankLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lines")
	assert.NilError(t, os.WriteFile(path, []byte("header\na  b\n\nc\n"), 0o644))

	var rows [][]string
	assert.NilError(t, Scan(path, 1, func(fields []string) { rows = append(rows, fields) }))
	assert.DeepEqual(t, rows, [][]string{{"a", "b"}, {"c"}})
}

func TestAddressRejectsAMalformedRow(t *testing.T) {
	for _, local := range []string{"", "0100007F", "zz:1F40", "01:1F40", "0100007F:zz"} {
		_, _, ok := Socket{Local: local}.Address()
		assert.Assert(t, !ok, local)
	}
}
