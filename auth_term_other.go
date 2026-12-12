//go:build !linux && !darwin

package main

import (
	"bufio"
	"io"
	"os"
)

// 其他平台直接读取一行，不关闭终端回显。
func readSecretLine(reader *bufio.Reader, out io.Writer, file *os.File) (string, error) {
	return readLine(reader)
}
