// Package sshconn provides SSH client connections and command execution
// helpers over established sessions.
package sshconn

import (
	"bytes"
	"context"
	"errors"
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

func (conn *Conn) User() string { return conn.user }
func (conn *Conn) Addr() string { return conn.addr }

// Connect establishes an SSH client connection using connstr and the specified
// private key file. If the key is passphrase-protected, it resolves the
// public key (falling back to <keyspec>.pub), queries ssh-agent for the
// matching signer, and closes the agent connection once dialing finishes.
func Connect(connstr, keyspec string) (*Conn, error) {
	user, addr, err := ParseConnstr(connstr)
	if err != nil {
		return nil, err
	}

	sig, err := parseKeyspec(keyspec)
	if err != nil {
		return nil, err
	}
	defer sig.Close()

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

// Run executes cmd on a new SSH session and waits for it to finish or for ctx
// to be canceled. It captures stdout and stderr into RunResult and reports
// exit status, signal, and execution errors.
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

const keepAliveMessage = "keepalive@openssh.com"

func (conn *Conn) Ping(ctx context.Context) error {
	ctx2, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	pingCh := make(chan error, 1)
	go func() {
		_, _, err := conn.client.SendRequest(keepAliveMessage, true, nil)
		pingCh <- err
	}()
	select {
	case err := <-pingCh:
		return err
	case <-ctx2.Done():
		return errors.Join(ctx2.Err(), conn.Close())
	}
}

func (conn *Conn) Close() error {
	return conn.client.Close()
}

func openKnownHosts() (ssh.HostKeyCallback, error) {
	homedir, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	name := filepath.Join(homedir, ".ssh", "known_hosts")
	return knownhosts.New(name)
}
