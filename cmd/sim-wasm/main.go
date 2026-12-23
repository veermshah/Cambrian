//go:build js && wasm

// Command sim-wasm is the simulator compiled for the browser: a visitor
// picks a seed and the same Go code that wrote the published runs evolves
// a fresh swarm on their own machine. It has no key and makes no calls, so
// it always runs the rule-based brain.
//
//	GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o site/public/wasm/sim.wasm ./cmd/sim-wasm
//
// It runs inside a web worker (site/public/wasm/worker.js) and exposes one
// function: cambrianRun(seed, onEpoch) -> Promise<bundle JSON>.
package main

import (
	"context"
	"encoding/json"
	"syscall/js"

	"github.com/veermshah/cambrian/internal/sim"
)

const (
	epochs      = 30
	holdoutDays = 10
)

func main() {
	js.Global().Set("cambrianRun", js.FuncOf(func(_ js.Value, args []js.Value) any {
		seed := uint64(args[0].Int())
		progress := args[1]
		return js.Global().Get("Promise").New(js.FuncOf(func(_ js.Value, p []js.Value) any {
			resolve, reject := p[0], p[1]
			go func() {
				body, err := run(seed, progress)
				if err != nil {
					reject.Invoke(err.Error())
					return
				}
				resolve.Invoke(body)
			}()
			return nil
		}))
	}))
	js.Global().Call("cambrianReady")
	select {}
}

func run(seed uint64, progress js.Value) (string, error) {
	r, err := sim.NewRunner(sim.Config{
		Seed: seed, Epochs: epochs, HoldoutDays: holdoutDays, Brain: sim.BrainOffline,
		OnEpoch: func(done int) { progress.Invoke(done, epochs) },
	})
	if err != nil {
		return "", err
	}
	b, err := r.Run(context.Background())
	if err != nil {
		return "", err
	}
	body, err := json.Marshal(b)
	return string(body), err
}
