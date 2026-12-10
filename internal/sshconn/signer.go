package sshconn

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

func resolvePublicKey(keyPath string, passErr *ssh.PassphraseMissingError) (ssh.PublicKey, error) {
	if passErr.PublicKey != nil {
		return passErr.PublicKey, nil
	}

	pubPath := keyPath + ".pub"
	pubBytes, err := os.ReadFile(pubPath)
	if err != nil {
		return nil, fmt.Errorf("passphrase required for %q and failed to read %q: %w", keyPath, pubPath, err)
	}

	pubKey, _, _, _, err := ssh.ParseAuthorizedKey(pubBytes)
	if err != nil {
		return nil, fmt.Errorf("passphrase required for %q and failed to parse %q: %w", keyPath, pubPath, err)
	}
	return pubKey, nil
}

func loadKeySigner(keyPath string) (ssh.Signer, io.Closer, error) {
	pemBytes, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, err
	}

	signer, err := ssh.ParsePrivateKey(pemBytes)
	if err == nil {
		return signer, nil, nil
	}

	var passErr *ssh.PassphraseMissingError
	if !errors.As(err, &passErr) {
		return nil, nil, err
	}

	targetPub, err := resolvePublicKey(keyPath, passErr)
	if err != nil {
		return nil, nil, err
	}

	conn, err := dialAgent()
	if err != nil {
		return nil, nil, err
	}

	signers, err := agent.NewClient(conn).Signers()
	if err != nil {
		conn.Close()
		return nil, nil, err
	}

	want := targetPub.Marshal()
	for _, s := range signers {
		if bytes.Equal(s.PublicKey().Marshal(), want) {
			return s, conn, nil
		}
	}

	conn.Close()
	return nil, nil, fmt.Errorf("passphrase-protected key %q (%s) not found in ssh-agent", keyPath, ssh.FingerprintSHA256(targetPub))
}
