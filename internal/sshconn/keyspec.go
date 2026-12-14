package sshconn

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
)

type SignCloser interface {
	ssh.Signer
	io.Closer
}

type signCloser struct {
	ssh.Signer
	io.Closer
}

func (sc *signCloser) Close() error {
	if sc.Closer == nil {
		return nil
	}
	return sc.Closer.Close()
}

func loadSigner(pubkey ssh.PublicKey) (SignCloser, error) {
	conn, err := dialAgent()
	if err != nil {
		return nil, err
	}
	signers, err := agent.NewClient(conn).Signers()
	if err != nil {
		conn.Close()
		return nil, err
	}
	want := pubkey.Marshal()
	for _, s := range signers {
		if bytes.Equal(s.PublicKey().Marshal(), want) {
			return &signCloser{Signer: s, Closer: conn}, nil
		}
	}
	conn.Close()
	return nil, fmt.Errorf("private key for %s not found in ssh-agent", ssh.FingerprintSHA256(pubkey))
}

func loadRawPublicKeySigner(keydata []byte) (SignCloser, error) {
	pubkey, _, _, _, err := ssh.ParseAuthorizedKey(keydata)
	if err != nil {
		return nil, err
	}
	return loadSigner(pubkey)
}

func loadPublicKeySigner(name string) (SignCloser, error) {
	pubBytes, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	pubkey, _, _, _, err := ssh.ParseAuthorizedKey(pubBytes)
	if err != nil {
		return nil, err
	}
	return loadSigner(pubkey)
}

func loadPrivateKeySigner(name string) (SignCloser, error) {
	pemBytes, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}

	signer, err := ssh.ParsePrivateKey(pemBytes)
	if err == nil {
		return &signCloser{Signer: signer}, nil
	}

	var passErr *ssh.PassphraseMissingError
	if !errors.As(err, &passErr) {
		return nil, err
	}

	if passErr.PublicKey != nil {
		return loadSigner(passErr.PublicKey)
	}
	return loadPublicKeySigner(name + ".pub")
}

func parseKeyspec(keyspec string) (SignCloser, error) {
	_, err := os.Stat(keyspec)
	if err != nil {
		if os.IsNotExist(err) {
			return loadRawPublicKeySigner([]byte(keyspec))
		}
		return nil, err
	}
	if filepath.Ext(keyspec) == ".pub" {
		return loadPublicKeySigner(keyspec)
	}
	return loadPrivateKeySigner(keyspec)
}
