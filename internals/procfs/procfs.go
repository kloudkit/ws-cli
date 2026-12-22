package procfs

import (
	"bufio"
	"encoding/hex"
	"iter"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var Root = "/proc"

func Path(parts ...string) string {
	return filepath.Join(append([]string{Root}, parts...)...)
}

func Scan(path string, skip int, handle func(fields []string)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	for i := 0; scanner.Scan(); i++ {
		if fields := strings.Fields(scanner.Text()); i >= skip && len(fields) > 0 {
			handle(fields)
		}
	}

	return scanner.Err()
}

type Process string

func Processes() ([]Process, error) {
	dirs, err := filepath.Glob(Path("[0-9]*"))

	processes := make([]Process, len(dirs))
	for i, dir := range dirs {
		processes[i] = Process(dir)
	}

	return processes, err
}

func (p Process) Executable() string {
	target, _ := os.Readlink(filepath.Join(string(p), "exe"))
	return target
}

func (p Process) Descriptors() ([]os.DirEntry, error) {
	return os.ReadDir(filepath.Join(string(p), "fd"))
}

func (p Process) OpenFiles() iter.Seq[string] {
	return func(yield func(string) bool) {
		descriptors, _ := p.Descriptors()

		for _, descriptor := range descriptors {
			target, err := os.Readlink(filepath.Join(string(p), "fd", descriptor.Name()))
			if err == nil && !yield(target) {
				return
			}
		}
	}
}

const (
	Established = "01"
	Listen      = "0A"
)

type Socket struct {
	Local string
	State string
	Inode string
}

func Sockets(table string) ([]Socket, error) {
	var sockets []Socket

	err := Scan(Path("self", "net", table), 1, func(fields []string) {
		fields = append(fields, make([]string, max(0, 10-len(fields)))...)
		sockets = append(sockets, Socket{Local: fields[1], State: fields[3], Inode: fields[9]})
	})

	return sockets, err
}

func (s Socket) Address() (host string, port int, ok bool) {
	hostHex, portHex, _ := strings.Cut(s.Local, ":")
	number, err := strconv.ParseUint(portHex, 16, 16)
	host, ok = Host(hostHex)

	return host, int(number), ok && err == nil
}

func Host(text string) (string, bool) {
	bytes, err := hex.DecodeString(text)
	if err != nil || (len(bytes) != net.IPv4len && len(bytes) != net.IPv6len) {
		return "", false
	}

	for word := 0; word < len(bytes); word += 4 {
		slices.Reverse(bytes[word : word+4])
	}

	return net.IP(bytes).String(), true
}
