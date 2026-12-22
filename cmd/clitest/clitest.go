package clitest

import (
	"bytes"
	"strings"

	"github.com/kloudkit/ws-cli/cmd/cli"
	"github.com/kloudkit/ws-cli/internals/testutil"
)

func Run(node cli.Node, stdin string, args ...string) (string, error) {
	var buffer bytes.Buffer
	err := run(node, stdin, &buffer, &buffer, args)

	return testutil.StripAnsi(buffer.String()), err
}

func Split(node cli.Node, stdin string, args ...string) (stdout, stderr string, err error) {
	var out, errOut bytes.Buffer
	err = run(node, stdin, &out, &errOut, args)

	return testutil.StripAnsi(out.String()), testutil.StripAnsi(errOut.String()), err
}

func run(node cli.Node, stdin string, out, errOut *bytes.Buffer, args []string) error {
	cmd := node.Build()

	cmd.SetIn(strings.NewReader(stdin))
	cmd.SetOut(out)
	cmd.SetErr(errOut)
	cmd.SetArgs(args)

	return cli.Execute(cmd.Execute)
}
