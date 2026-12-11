package command

import (
	"context"
	"fmt"
	"io"
)

// Logged is a Runner that writes every command into a log before it runs it, the way it would be typed, and behind
// it what the program prints. A writer the command names itself is left alone.
func Logged(r Runner, log io.Writer) Runner {
	return logged{runner: r, log: log}
}

type logged struct {
	runner Runner
	log    io.Writer
}

func (l logged) Run(ctx context.Context, c Command) error {
	if _, err := fmt.Fprintf(l.log, "\n$ %s\n", c); err != nil {
		return err
	}
	if c.Out == nil {
		c.Out = l.log
	}
	if c.Err == nil {
		c.Err = l.log
	}
	return l.runner.Run(ctx, c)
}
