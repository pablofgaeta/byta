//go:build unix

package main

import "syscall"

func execProcess(binary string, argv []string, env []string) (int, error) {
	if err := syscall.Exec(binary, argv, env); err != nil {
		return 1, err
	}
	return 0, nil
}
