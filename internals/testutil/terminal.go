package testutil

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
	"gotest.tools/v3/assert"
)

type Terminal struct {
	controller *os.File
	started    time.Time
	process    *exec.Cmd
	mu         sync.Mutex
	screen     bytes.Buffer
	drained    chan struct{}
}

func StartInTerminal(t *testing.T, command *exec.Cmd) *Terminal {
	t.Helper()

	controller, err := os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	assert.NilError(t, err)
	t.Cleanup(func() { _ = controller.Close() })

	assert.NilError(t, unix.IoctlSetPointerInt(int(controller.Fd()), unix.TIOCSPTLCK, 0))
	number, err := unix.IoctlGetInt(int(controller.Fd()), unix.TIOCGPTN)
	assert.NilError(t, err)
	assert.NilError(t, unix.IoctlSetWinsize(int(controller.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 40, Col: 120}))

	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	assert.NilError(t, err)
	defer tty.Close()

	command.Env = append([]string{"TERM=xterm-256color"}, command.Env...)
	command.Stdin, command.Stdout, command.Stderr = tty, tty, tty
	command.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}

	terminal := &Terminal{controller: controller, started: time.Now(), process: command, drained: make(chan struct{})}
	assert.NilError(t, command.Start())
	t.Cleanup(func() { _ = command.Process.Kill() })

	go func() {
		defer close(terminal.drained)
		_, _ = io.Copy(terminal, controller)
	}()

	return terminal
}

func (t *Terminal) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.screen.Write(p)
}

func (t *Terminal) Type(keys string) { _, _ = t.controller.WriteString(keys) }

func (t *Terminal) Screen() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.screen.String()
}

func (t *Terminal) Await(test *testing.T, text string) {
	test.Helper()

	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if strings.Contains(StripAnsi(t.Screen()), text) {
			return
		}
	}

	test.Fatalf("the terminal never showed %q:\n%s\n%q", text, StripAnsi(t.Screen()), t.Screen())
}

func (t *Terminal) Wait() (code int, took time.Duration) {
	watchdog := time.AfterFunc(20*time.Second, func() { _ = t.process.Process.Kill() })
	defer watchdog.Stop()

	_ = t.process.Wait()
	took = time.Since(t.started)
	<-t.drained

	return t.process.ProcessState.ExitCode(), took
}
