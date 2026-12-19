package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/bidirekt/bidirekt/internal"
)

// stays under the 10s Docker waits between SIGTERM and SIGKILL
const shutdownTimeout = 8 * time.Second

func main() {
	switch subcommand(os.Args) {
	case "healthcheck":
		if err := internal.Healthcheck(); err != nil {
			log.Fatalf("healthcheck: %v", err)
		}
		return
	case "migrate":
		os.Exit(internal.Migrate(os.Stderr))
	case "create-admin":
		os.Exit(internal.CreateAdmin(os.Args[2:], os.Stdin, os.Stdout, os.Stderr))
	case "issue-link":
		os.Exit(internal.IssueLink(os.Args[2:], os.Stdout, os.Stderr))
	}

	components, err := internal.Run()
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()

	listenErr := make(chan error, 1)
	go func() { listenErr <- components.Server.Listen(components.ListenAddr) }()

	select {
	case err := <-listenErr:
		log.Fatalf("server: %v", err)
	case <-ctx.Done():
	}

	if err := components.Server.ShutdownWithTimeout(shutdownTimeout); err != nil {
		log.Printf("shutdown: %v", err)
	}
	components.Databases.Close()
}

func subcommand(arguments []string) string {
	if len(arguments) > 1 {
		return arguments[1]
	}

	return ""
}
