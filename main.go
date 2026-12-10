package main

import (
	"context"
	"flag"
	"fmt"
	"log"

	"github.com/koron/mcssh/internal/sshconn"
)

func main() {
	flag.Parse()
	if flag.NArg() != 2 {
		log.Fatal("USAGE: sshconn <CONNECT_STRING> <KEY_FILE>")
	}

	conn, err := sshconn.Connect(flag.Arg(0), flag.Arg(1))
	if err != nil {
		log.Printf("failed to connect: %s", err)
		return
	}
	defer conn.Close()

	result, err := conn.Run(context.Background(), "whoami")
	if err != nil {
		log.Printf("failed to run: %s", err)
		return
	}
	fmt.Printf("whoami -> %q\n", result.Stdout.String())

	result2, err := conn.Run(context.Background(), "id")
	if err != nil {
		log.Printf("failed to run: %s", err)
		return
	}
	fmt.Printf("id -> %q\n", result2.Stdout.String())
}
