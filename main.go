package main

import (
	"bytes"
	"context"
	"flag"
	"log"
	"log/slog"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/koron/mcssh/internal/config"
	"github.com/koron/mcssh/internal/connpool"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var (
	globalConfig *config.Config
	globalPool   *connpool.Pool

	runlog *slog.Logger
)

type RunInput struct {
	Host           string `json:"host" jsonschema:"target host name defined in configuration (empty for single-connection mode or default host)"`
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

func runTool(ctx context.Context, req *mcp.CallToolRequest, input *RunInput) (*mcp.CallToolResult, *RunOutput, error) {
	conn, err := globalPool.Get(ctx, input.Host)
	if err != nil {
		return nil, nil, err
	}

	start := time.Now()
	result, err := conn.Run(ctx, input.Command)
	if err != nil {
		log.Printf("failed to run: %s", err)
		return nil, nil, err
	}
	dur := time.Since(start)
	runlog.Info("run",
		slog.Time("start_at", start),
		slog.Duration("duration_ns", dur),
		slog.String("host", input.Host),
		slog.String("user", conn.User()),
		slog.String("addr", conn.Addr()),
		slog.String("command", input.Command),
		slog.Bool("ok", result.OK),
		slog.String("stdout", result.Stdout.String()),
		slog.String("stderr", result.Stderr.String()),
		slog.Int("exit_status", result.ExitStatus),
		slog.String("signal", result.Signal),
		slog.String("error", errToStr(result.Error)),
	)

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

type ListHostsInput struct {
}

type ListHostsOutput struct {
	Hosts []string `json:"hosts" jsonschema:"list of configured host names available for the run tool"`
}

func listHostsTool(ctx context.Context, req *mcp.CallToolRequest, input *ListHostsInput) (*mcp.CallToolResult, *ListHostsOutput, error) {
	return nil, &ListHostsOutput{
		Hosts: slices.Sorted(maps.Keys(globalConfig.Hosts)),
	}, nil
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

const (
	defaultRunlog = "mcssh-runlog.jsonl"
	defaultConfig = "mcssh.conf"
)

func run() error {
	var (
		optRunlog string
		optConfig string
	)
	flag.StringVar(&optRunlog, "runlog", defaultRunlog, `log file of executed commands`)
	flag.StringVar(&optConfig, "config", defaultConfig, `configuration JSON file`)
	flag.Parse()

	runlogf, err := os.OpenFile(optRunlog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0666)
	if err != nil {
		return err
	}
	defer runlogf.Close()
	runlog = slog.New(slog.NewJSONHandler(runlogf, &slog.HandlerOptions{
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			switch a.Key {
			case slog.TimeKey, slog.LevelKey, slog.MessageKey, slog.SourceKey:
				return slog.Attr{}
			}
			return a
		},
	}))

	cnf, err := config.LoadFile(optConfig)
	if err != nil {
		if !os.IsNotExist(err) {
			return err
		}
		// Setup dummy configuration
		cnf = &config.Config{}
	}
	globalConfig = cnf

	globalPool = connpool.New(globalConfig.Hosts)

	// TODO:
	//if flag.NArg() != 2 {
	//	return errors.New("USAGE: mcssh <CONNECT_STRING> <KEY_FILE>")
	//}

	server := mcp.NewServer(&mcp.Implementation{
		Name:    "ssh",
		Version: "v0.0.1",
	}, nil)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "run",
		Description: "run a non-interactive command over the connected SSH session",
	}, runTool)
	mcp.AddTool(server, &mcp.Tool{
		Name:        "list_hosts",
		Description: "retrieve the list of hosts that can be specified for the run tool",
	}, listHostsTool)
	if err := server.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		return err
	}

	return nil
}
