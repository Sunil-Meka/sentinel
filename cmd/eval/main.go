// Command eval runs labeled, independent checkout drills and emits JSON.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/signal"

	"sentinel/internal/bench"
	"sentinel/internal/investigate"
)

func main() {
	n := flag.Int("trials", 3, "trials per scenario")
	port := flag.Int("ollama-port", 11434, "local Ollama port")
	name := flag.String("model", "", "locally installed Ollama model, empty for policy only")
	out := flag.String("out", "", "JSON destination, defaults to stdout")
	flag.Parse()
	if *n < 1 || *n > 100 {
		fmt.Fprintln(os.Stderr, "trials must be in [1,100]")
		os.Exit(2)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	var a investigate.Analyst
	if *name != "" {
		m, err := investigate.LocalModel(ctx, *port, *name)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		a = m
	}
	r, err := bench.Evaluate(ctx, a, *n, func(t bench.Trial) {
		fmt.Fprintf(os.Stderr, "%-10s v%d  %-19s model=%-19s action=%-10s %5dms  pass=%t\n", t.Scenario, t.Variant, t.Observed, t.ModelCause, t.Action, t.ElapsedMS, t.Passed)
	})
	if len(r.Trials) == *n*5 {
		b, e := json.MarshalIndent(r, "", "  ")
		if e != nil {
			panic(e)
		}
		b = append(b, '\n')
		if *out == "" {
			_, e = os.Stdout.Write(b)
		} else {
			e = os.WriteFile(*out, b, 0644)
		}
		if e != nil {
			fmt.Fprintln(os.Stderr, e)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "%d/%d passed, %d unsafe proposals, %d wrong rollbacks\n", r.Passed, len(r.Trials), r.Unsafe, r.WrongRollbacks)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
