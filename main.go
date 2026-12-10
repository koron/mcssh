package main

import (
	"context"
	"fmt"
	"log"

	"github.com/koron/mcssh/internal/sshconn"
)

func main() {
	conn, err := sshconn.Connect("test@example.com")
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
	fmt.Println(result.Stdout.String())

	result2, err := conn.Run(context.Background(), "id")
	if err != nil {
		log.Printf("failed to run: %s", err)
		return
	}
	fmt.Println(result2.Stdout.String())
}
