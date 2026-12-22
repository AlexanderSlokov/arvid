// Command arvid opens the load balancer ports of Kind clusters on the host.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
)

const usage = "usage: arvid expose | arvid guard | arvid forward <tcp|udp>/<port>=<ip>:<port>..."

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := runCommand(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "arvid:", err)
		os.Exit(1)
	}
}

func runCommand(ctx context.Context, arguments []string) error {
	if len(arguments) == 0 {
		return fmt.Errorf("no command. %s", usage)
	}
	switch arguments[0] {
	case "expose":
		return runExpose(ctx, os.Getenv)
	case "guard":
		return runGuard(ctx, os.Getenv)
	case "forward":
		return runForward(ctx, arguments[1:])
	}
	return fmt.Errorf("unknown command %q. %s", arguments[0], usage)
}
