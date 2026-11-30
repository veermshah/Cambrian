// Command start is the container entrypoint. It brings a fresh database
// to a runnable state, then hands the process over to the swarm:
//
//  1. /swarm with MIGRATE_ONLY=1 applies migrations and exits.
//  2. /init-treasury creates the treasury wallets (idempotent).
//  3. /seed-nodes $BOOTSTRAP_SEED seeds the first agents, when set
//     (idempotent: existing names are skipped).
//  4. exec /swarm.
//
// It exists because the runtime image is scratch, with no shell to chain
// these steps, and free hosts give no way to run one-off commands.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
)

func main() {
	bin := func(name string) string {
		if dir := os.Getenv("CAMBRIAN_BIN_DIR"); dir != "" {
			return dir + "/" + name
		}
		return "/" + name
	}
	steps := [][]string{{bin("init-treasury")}}
	if seed := os.Getenv("BOOTSTRAP_SEED"); seed != "" {
		steps = append(steps, []string{bin("seed-nodes"), seed})
	}

	migrate := exec.Command(bin("swarm"))
	migrate.Env = append(os.Environ(), "MIGRATE_ONLY=1")
	migrate.Stdout, migrate.Stderr = os.Stdout, os.Stderr
	if err := migrate.Run(); err != nil {
		fail("migrations", err)
	}
	for _, s := range steps {
		cmd := exec.Command(s[0], s[1:]...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Run(); err != nil {
			fail(s[0], err)
		}
	}
	swarm := bin("swarm")
	if err := syscall.Exec(swarm, []string{swarm}, os.Environ()); err != nil {
		fail("exec swarm", err)
	}
}

func fail(step string, err error) {
	fmt.Fprintf(os.Stderr, "start: %s: %v\n", step, err)
	os.Exit(1)
}
