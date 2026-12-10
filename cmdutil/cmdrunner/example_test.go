// Copyright 2026 cloudeng llc. All rights reserved.
// Use of this source code is governed by the Apache-2.0
// license that can be found in the LICENSE file.

package cmdrunner_test

import (
	"context"
	"fmt"
	"os"
	"strings"

	"cloudeng.io/cmdutil/cmdrunner"
)

func ExampleChain() {
	ctx := context.Background()
	dryRun := cmdrunner.NewDryRunExecutor(func(spec cmdrunner.Spec) {
		fmt.Printf("[%s] %s\n", spec.Dir, cmdrunner.FormatCommandLine(spec.Name, spec.Args...))
	})

	runTests := true
	c := cmdrunner.New(
		cmdrunner.WithExecutor(dryRun),
		cmdrunner.WithDir("/repo"),
	).
		Run(ctx, "git", "fetch", "origin").
		InDir("/repo/sub", func(c *cmdrunner.Chain) {
			c.When(runTests, func(c *cmdrunner.Chain) {
				c.Run(ctx, "go", "test", "./...")
			})
		}).
		Shell(ctx, "gofmt -l .")

	if err := c.Err(); err != nil {
		fmt.Println("error:", err)
	}

	// Output:
	// [/repo] git fetch origin
	// [/repo/sub] go test ./...
	// [/repo] gofmt -l .
}

func ExampleChain_pipeAndThen() {
	ctx := context.Background()

	c := cmdrunner.New().
		Shell(ctx, `printf "hello world"`).
		Pipe(ctx, "tr", "a-z", "A-Z").
		Then(ctx, func(_ context.Context, _ *cmdrunner.Chain, prev cmdrunner.Result) {
			fmt.Println(strings.TrimSpace(prev.Output()))
		})

	if err := c.Err(); err != nil {
		fmt.Println("error:", err)
	}

	// Output:
	// HELLO WORLD
}

func ExampleNewExpander() {
	ctx := context.Background()
	_ = os.Setenv("CMDRUNNER_EXAMPLE_VAR", "world")

	exp := cmdrunner.NewExpander("example",
		cmdrunner.WithTemplateVars(struct{ Greeting string }{Greeting: "hello"}),
	)

	c := cmdrunner.New(
		cmdrunner.WithExpander(exp),
	).Run(ctx, "echo", "{{.Greeting}}", "${CMDRUNNER_EXAMPLE_VAR}")

	if err := c.Err(); err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println(strings.TrimSpace(c.Last().Output()))

	// Output:
	// hello world
}
