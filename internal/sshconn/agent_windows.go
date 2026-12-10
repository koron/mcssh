//go:build windows

package sshconn

import (
	"fmt"
	"io"
	"os"
	"syscall"
)

const agentPipe = `\\.\pipe\openssh-ssh-agent`

func dialAgent() (io.ReadWriteCloser, error) {
	ptr, err := syscall.UTF16PtrFromString(agentPipe)
	if err != nil {
		return nil, err
	}
	h, err := syscall.CreateFile(ptr,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil,
		syscall.OPEN_EXISTING,
		syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OVERLAPPED,
		0)
	if err != nil {
		return nil, fmt.Errorf("failed to CreateFile: %w", err)
	}
	return os.NewFile(uintptr(h), agentPipe), nil
}
