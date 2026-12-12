package main

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"log"

	"github.com/koron/mcssh/internal/sshconn"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var globalConn *sshconn.Conn

type RunInput struct {
	Command        string `json:"command" jsonschema:"non-interactive shell command to execute on the remote server"`
	SuppressStderr bool   `json:"suppress_stderr,omitempty" jsonschema:"if true, omit stderr from the returned output"`
	MaxStdoutBytes int    `json:"max_stdout_bytes,omitempty" jsonschema:"maximum number of bytes to return from stdout (0 means no limit)"`
}

type RunOutput struct {
	OK         bool   `json:"ok" jsonschema:"true if the command completed with exit status 0 and no error"`
	Stdout     string `json:"stdout" jsonschema:"standard output captured from the command"`
	Stderr     string `json:"stderr" jsonschema:"standard error captured from the command"`
	ExitStatus int    `json:"exit_status" jsonschema:"process exit status code (0 on success, non-zero on failure; -1 if terminated without messages)"`
	Signal     string `json:"signal" jsonschema:"signal name if the process was terminated by a signal, otherwise empty"`
	Error      string `json:"error" jsonschema:"error message if execution failed, was canceled, or timed out; empty otherwise"`
}

func runCmd(ctx context.Context, req *mcp.CallToolRequest, input *RunInput) (*mcp.CallToolResult, *RunOutput, error) {
	if globalConn == nil {
		return nil, nil, errors.New("no SSH connections established")
	}
	result, err := globalConn.Run(ctx, input.Command)
	if err != nil {
		return nil, nil, err
	}
	output := RunOutput{
		OK:         result.OK,
		Stdout:     limitBytesString(result.Stdout, input.MaxStdoutBytes),
		ExitStatus: result.ExitStatus,
		Signal:     result.Signal,
		Error:      errToStr(result.Error),
	}
	if !input.SuppressStderr {
		output.Stderr = result.Stderr.String()
	}
	return nil, &output, nil
}

func limitBytesString(bb *bytes.Buffer, maxBytes int) string {
	b := bb.Bytes()
	if maxBytes <= 0 || len(b) <= maxBytes {
		return string(b)
	}
	return string(b[:maxBytes])
}

func errToStr(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func main() {
	if err := run(); err != nil {
		log.Fatal(err)
	}
}

func run() error {
	flag.Parse()
	if flag.NArg() != 2 {
		return errors.New("USAGE: mcssh <CONNECT_STRING> <KEY_FILE>")
	}

	conn, err := sshconn.Connect(flag.Arg(0), flag.Arg(1))
	if err != nil {
		return fmt.Errorf("failed to connect: %w", err)
	}
	defer conn.Close()

	globalConn = conn

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "ssh",
		Version: "v0.0.1",
	}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "run",
		Description: "run a non-interactive command over the connected SSH session",
	}, runCmd)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		return err
	}

	return nil
}
