package sshconn

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
)

type Conn struct {
	user   string
	addr   string
	client *ssh.Client
}

func Connect(connstr, keyfile string) (*Conn, error) {
	user, addr, err := parseConnstr(connstr)
	if err != nil {
		return nil, err
	}

	sig, closer, err := loadKeySigner(keyfile)
	if err != nil {
		return nil, err
	}
	if closer != nil {
		defer closer.Close()
	}

	hostKeyCallback, err := openKnownHosts()
	if err != nil {
		return nil, err
	}

	config := &ssh.ClientConfig{
		User: user,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(sig),
		},
		HostKeyCallback: hostKeyCallback,
	}
	client, err := ssh.Dial("tcp", addr, config)
	if err != nil {
		return nil, err
	}

	return &Conn{
		user:   user,
		addr:   addr,
		client: client,
	}, nil
}

type RunResult struct {
	OK     bool
	Stdout *bytes.Buffer
	Stderr *bytes.Buffer

	ExitStatus int
	Signal     string
	Error      error
}

func (conn *Conn) Run(ctx context.Context, cmd string) (*RunResult, error) {
	session, err := conn.client.NewSession()
	if err != nil {
		return nil, err
	}
	defer session.Close()

	var stdout, stderr bytes.Buffer
	session.Stdout = &stdout
	session.Stderr = &stderr

	if err := session.Start(cmd); err != nil {
		return nil, err
	}

	if err = conn.waitSession(ctx, session); err != nil {
		switch e := err.(type) {
		case *ssh.ExitError:
			wm := e.Waitmsg
			return &RunResult{
				OK:         false,
				Stdout:     &stdout,
				Stderr:     &stderr,
				ExitStatus: wm.ExitStatus(),
				Signal:     wm.Signal(),
				Error:      err,
			}, nil
		default:
			return &RunResult{
				OK:         false,
				Stdout:     &stdout,
				Stderr:     &stderr,
				ExitStatus: -1,
				Error:      err,
			}, nil
		}
	}

	return &RunResult{
		OK:         true,
		Stdout:     &stdout,
		Stderr:     &stderr,
		ExitStatus: 0,
	}, nil
}

func (conn *Conn) waitSession(ctx context.Context, session *ssh.Session) error {
	waitCh := make(chan error, 1)
	go func() {
		waitCh <- session.Wait()
	}()
	select {
	case err := <-waitCh:
		return err
	case <-ctx.Done():
		session.Signal(ssh.SIGKILL)
		timer := time.NewTimer(500 * time.Millisecond)
		defer timer.Stop()
		select {
		case err := <-waitCh:
			return err
		case <-timer.C:
			session.Close()
			return <-waitCh
		}
	}
}

func (conn *Conn) Close() {
	conn.client.Close()
}

func openKnownHosts() (ssh.HostKeyCallback, error) {
	homedir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	name := filepath.Join(homedir, ".ssh", "known_hosts")
	return knownhosts.New(name)
}
