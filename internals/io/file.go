package io

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const DefaultFileMode fs.FileMode = 0o600

func FileExists(path string) bool {
	_, err := os.Stat(path)
	return !os.IsNotExist(err)
}

type ExistsError string

func (path ExistsError) Error() string {
	return "file " + string(path) + " exists, use --force to overwrite"
}

func CanOverride(path string, force bool) bool {
	return force || !FileExists(path)
}

func ParseFileMode(modeStr string) (fs.FileMode, error) {
	modeStr = strings.TrimSpace(modeStr)
	if modeStr == "" {
		return DefaultFileMode, nil
	}

	digits, octal := strings.CutPrefix(strings.ToLower(modeStr), "0o")
	mode, err := strconv.ParseUint(digits, 8, 32)

	switch {
	case err != nil:
		return 0, fmt.Errorf("invalid file mode [%s]: write it in octal, such as 0o600", modeStr)
	case mode > 0o777:
		return 0, fmt.Errorf("invalid file mode [%s]: exceeds 0o777", modeStr)
	case !octal:
		return 0, fmt.Errorf("invalid file mode [%s]: write it as 0o%03o", modeStr, mode)
	}

	return fs.FileMode(mode), nil
}

func CopyFile(source, dest string) error {
	stats, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("cannot stat source file: %w", err)
	}

	if !stats.Mode().IsRegular() {
		return fmt.Errorf("%s is not a regular file", source)
	}

	data, err := os.ReadFile(source)
	if err != nil {
		return fmt.Errorf("cannot open source file: %w", err)
	}

	if err := os.WriteFile(dest, data, 0o666); err != nil {
		return fmt.Errorf("cannot copy file: %w", err)
	}

	return nil
}

func WriteSecureFile(filePath string, content []byte, fileMode fs.FileMode, force bool) error {
	if !CanOverride(filePath, force) {
		return ExistsError(filePath)
	}

	if err := os.MkdirAll(filepath.Dir(filePath), fileMode&0o077|0o700); err != nil {
		return fmt.Errorf("cannot create parent directory: %w", err)
	}

	file, err := os.OpenFile(filePath, os.O_WRONLY|os.O_CREATE, fileMode)
	if err != nil {
		return fmt.Errorf("cannot open file: %w", err)
	}

	if err := errors.Join(overwrite(file, content, fileMode), file.Close()); err != nil {
		return fmt.Errorf("cannot write to file: %w", err)
	}

	return nil
}

func overwrite(file *os.File, content []byte, mode fs.FileMode) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}

	if info.Mode().IsRegular() {
		if err := file.Chmod(mode); err != nil {
			return err
		}

		if err := file.Truncate(0); err != nil {
			return err
		}
	}

	_, err = file.Write(content)

	return err
}

func ReadInput(arg string, reader io.Reader) (string, error) {
	if arg != "-" {
		return arg, nil
	}

	data, err := io.ReadAll(reader)
	if err != nil {
		return "", fmt.Errorf("cannot read from stdin: %w", err)
	}

	return string(data), nil
}

func ReadPassword(reader io.Reader) (string, error) {
	password, err := ReadInput("-", reader)
	if err == nil && strings.TrimSpace(password) == "" {
		err = errors.New("empty password provided")
	}

	return password, err
}
