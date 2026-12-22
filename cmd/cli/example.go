package cli

import "strings"

type Example struct {
	Note string
	Line string
}

type Examples []Example

func (es Examples) String() string {
	blocks := make([]string, len(es))
	for i, e := range es {
		blocks[i] = "# " + e.Note + "\n" + e.Line
	}

	return strings.Join(blocks, "\n\n")
}
