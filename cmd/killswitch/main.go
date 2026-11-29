// Command killswitch halts or resumes all trading in a running swarm.
//
//	go run ./cmd/killswitch status
//	go run ./cmd/killswitch on "reason"
//	go run ./cmd/killswitch off
//
// It writes one Redis key (REDIS_URL) that every swarm process checks
// every few seconds. While the switch is on, no agent ticks; the process,
// API and site stay up. The loss stop (MAX_TOTAL_LOSS_USD) turns the same
// switch on, and only this command turns it off.
package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/veermshah/cambrian/internal/redis"
	"github.com/veermshah/cambrian/internal/runtime"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "killswitch:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: killswitch status | on [reason] | off")
	}
	url := os.Getenv("REDIS_URL")
	if url == "" {
		return fmt.Errorf("REDIS_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	bus, err := redis.New(ctx, url)
	if err != nil {
		return err
	}
	defer bus.Close()

	switch args[0] {
	case "status":
		reason, err := runtime.KillSwitchOn(ctx, bus)
		if err != nil {
			return err
		}
		if reason == "" {
			fmt.Println("off: agents are trading")
		} else {
			fmt.Println("on:", reason)
		}
	case "on":
		reason := "manual"
		if len(args) > 1 {
			reason = "manual: " + strings.Join(args[1:], " ")
		}
		reason += " (" + time.Now().UTC().Format(time.RFC3339) + ")"
		if err := bus.Set(ctx, runtime.KillSwitchKey, reason, 0); err != nil {
			return err
		}
		fmt.Println("on: every agent stops within a few seconds")
	case "off":
		if err := bus.Set(ctx, runtime.KillSwitchKey, "", time.Second); err != nil {
			return err
		}
		fmt.Println("off: agents resume on their next tick")
	default:
		return fmt.Errorf("unknown command %q", args[0])
	}
	return nil
}
