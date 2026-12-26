// Package repl runs the interactive ipsql prompt.
package repl

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/reeflective/readline"
)

// Handler runs what the user types. meta.Commands satisfies it.
type Handler interface {
	// Run runs a backslash meta-command line such as `\dt`.
	Run(ctx context.Context, input string) error
	// Query runs SQL and writes its result.
	Query(ctx context.Context, sql string) error
}

// Options configures Run.
type Options struct {
	// Database names the connected database in the prompt.
	Database string
	Handler  Handler
	// Out receives the goodbye message; Err receives command errors.
	Out, Err io.Writer
}

// Run reads and runs input until the user quits or input ends.
func Run(ctx context.Context, opts Options) error {
	shell := newShell(opts.Database)
	for {
		line, err := shell.Readline()
		switch {
		case errors.Is(err, readline.ErrInterrupt):
			continue
		case errors.Is(err, io.EOF):
			return nil
		case err != nil:
			return fmt.Errorf("read input: %w", err)
		}
		if quit := execute(ctx, opts, line); quit {
			return nil
		}
	}
}

func newShell(database string) *readline.Shell {
	primary, secondary := database+"=# ", database+"-# "
	shell := readline.NewShell()
	shell.Config.Set("multiline-column", true)
	// Insert a terminal paste as one buffer so embedded newlines don't submit commands.
	shell.Config.Set("enable-bracketed-paste", true)
	shell.Prompt.Primary(func() string { return primary })
	shell.Prompt.Secondary(func() string { return secondary })
	shell.AcceptMultiline = func(line []rune) bool { return inputComplete(string(line)) }
	return shell
}

// inputComplete reports whether line is ready to run: an empty line, a quit
// command, a meta-command, or SQL ending in a semicolon. Otherwise the prompt
// continues on the next line.
func inputComplete(line string) bool {
	input := strings.TrimSpace(line)
	return input == "" || input == "exit" || strings.HasPrefix(input, `\`) || strings.HasSuffix(input, ";")
}

// execute runs one line of input and reports whether the user asked to quit.
func execute(ctx context.Context, opts Options, line string) (quit bool) {
	input := strings.TrimSpace(line)
	switch {
	case input == "":
		return false
	case input == `\q` || input == "exit":
		fmt.Fprintln(opts.Out, "Bye bye")
		return true
	case strings.HasPrefix(input, `\`):
		if err := opts.Handler.Run(ctx, input); err != nil {
			fmt.Fprintln(opts.Err, err)
		}
	default:
		if err := opts.Handler.Query(ctx, line); err != nil {
			fmt.Fprintf(opts.Err, "query failed: %v\n", line)
			fmt.Fprintf(opts.Err, "error: %+v\n", err)
		}
	}
	return false
}
