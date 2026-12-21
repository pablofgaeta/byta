//go:build unix

package main

import (
	"fmt"
	"syscall"
)

func execProcess(binary string, argv []string, env []string) (int, error) {
	if err := syscall.Exec(binary, argv, env); err != nil {
		return 1, err
	}
	return 0, nil
}

func ensurePrivateDir(dir string) error {
	fd, err := syscall.Open(dir, syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return fmt.Errorf("could not open profile directory %q: %w", dir, err)
	}
	defer syscall.Close(fd)

	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		return fmt.Errorf("could not inspect profile directory %q: %w", dir, err)
	}
	if st.Mode&syscall.S_IFMT != syscall.S_IFDIR {
		return fmt.Errorf("profile path %q exists and is not a directory", dir)
	}
	if err := syscall.Fchmod(fd, 0o700); err != nil {
		return fmt.Errorf("could not set permissions on %q: %w", dir, err)
	}
	return nil
}
