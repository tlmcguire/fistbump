//go:build darwin || linux

package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"unsafe"
)

// ttyPassword prompts on the controlling terminal with echo off. It opens /dev/tty, so a piped
// standard input does not stop the prompt, and fails (never hangs) when there is no terminal.
func ttyPassword(prompt string) (string, error) {
	tty, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return "", errors.New("no terminal available")
	}
	defer tty.Close()
	fd := tty.Fd()
	old, err := getTermios(fd)
	if err != nil {
		return "", errors.New("no terminal available")
	}
	quiet := *old
	quiet.Lflag &^= syscall.ECHO
	if err := setTermios(fd, &quiet); err != nil {
		return "", errors.New("cannot turn off echo on the terminal")
	}
	defer func() {
		setTermios(fd, old)
		fmt.Fprintln(tty)
	}()
	fmt.Fprint(tty, prompt)
	var line []byte
	buf := make([]byte, 1)
	for {
		n, err := tty.Read(buf)
		if n == 1 {
			if buf[0] == '\n' || buf[0] == '\r' {
				break
			}
			line = append(line, buf[0])
		}
		if err != nil {
			if len(line) == 0 {
				return "", errors.New("no password entered")
			}
			break
		}
	}
	return strings.TrimRight(string(line), "\r\n"), nil
}

func getTermios(fd uintptr) (*syscall.Termios, error) {
	var t syscall.Termios
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, ioctlGet, uintptr(unsafe.Pointer(&t))); e != 0 {
		return nil, e
	}
	return &t, nil
}

func setTermios(fd uintptr, t *syscall.Termios) error {
	if _, _, e := syscall.Syscall(syscall.SYS_IOCTL, fd, ioctlSet, uintptr(unsafe.Pointer(t))); e != 0 {
		return e
	}
	return nil
}
