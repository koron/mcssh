//go:build !windows && !unix

package sshconn

import (
	"errors"
	"io"
)

func dialAgent() (io.ReadWriteCloser, error) {
	return nil, errors.New("ssh-agent not supported")
}
