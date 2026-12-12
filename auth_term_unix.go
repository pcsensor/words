//go:build linux || darwin

package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"runtime"
	"syscall"
	"unsafe"
)

// 在支持的终端上关闭回显后读取一行密码；失败时退回普通行读取。
func readSecretLine(reader *bufio.Reader, out io.Writer, file *os.File) (string, error) {
	if file == nil {
		return readLine(reader)
	}
	getRequest := uintptr(0x5401) // Linux TCGETS
	setRequest := uintptr(0x5402) // Linux TCSETS
	if runtime.GOOS == "darwin" {
		getRequest = 0x8048740e // macOS TCGETS
		setRequest = 0x80487410 // macOS TCSETS
	}
	var oldState syscall.Termios
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, file.Fd(), getRequest, uintptr(unsafe.Pointer(&oldState)), 0, 0, 0); errno != 0 {
		return readLine(reader)
	}
	newState := oldState
	newState.Lflag &^= syscall.ECHO
	if _, _, errno := syscall.Syscall6(syscall.SYS_IOCTL, file.Fd(), setRequest, uintptr(unsafe.Pointer(&newState)), 0, 0, 0); errno != 0 {
		return readLine(reader)
	}
	defer func() {
		_, _, _ = syscall.Syscall6(syscall.SYS_IOCTL, file.Fd(), setRequest, uintptr(unsafe.Pointer(&oldState)), 0, 0, 0)
		fmt.Fprintln(out)
	}()
	return readLine(reader)
}
