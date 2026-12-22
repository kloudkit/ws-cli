package env

import (
	"cmp"
	"os"
)

func String(key string, fallback ...string) string {
	return cmp.Or(os.Getenv(key), cmp.Or(fallback...))
}

func Home() string {
	return String("HOME", "/home/kloud")
}

func IsSSHSession() bool {
	return cmp.Or(os.Getenv("SSH_CONNECTION"), os.Getenv("SSH_CLIENT"), os.Getenv("SSH_TTY")) != ""
}
