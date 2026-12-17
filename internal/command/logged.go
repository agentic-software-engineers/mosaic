package command

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// Of a program that failed, Logged keeps the last lines for the developer: so many lines, each of so many
// characters, out of so many bytes at the end of what the program printed.
const (
	saidLines = 3
	saidWidth = 200
	saidBytes = 4096
)

// Logged is a Runner that writes every command into a log before it runs it, the way it would be typed, and behind
// it what the program prints. A writer the command names itself is left alone. Of a program that ends with an exit
// code other than 0 it keeps the last lines it wrote into the log, in the Exit it hands back.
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
	// One writer for both, so that the lines of the program keep their order in the log and in what is kept.
	end := &tail{}
	both := io.MultiWriter(l.log, end)
	if c.Out == nil {
		c.Out = both
	}
	if c.Err == nil {
		c.Err = both
	}
	err := l.runner.Run(ctx, c)
	// Only the exit of this very program gets its lines: an error that wraps one is handed back as it is.
	if exit, ok := err.(Exit); ok { //nolint:errorlint // an exit that is wrapped keeps its wrapping
		exit.Said = end.lines()
		return exit
	}
	return err
}

// tail keeps the end of what a program prints.
type tail struct {
	end []byte
	// cut says that the start of what is kept is no longer the start of what the program printed.
	cut bool
}

func (t *tail) Write(p []byte) (int, error) {
	t.end = append(t.end, p...)
	// Trimmed only at twice the size, so that a program that prints much does not make a copy with every line.
	if len(t.end) > 2*saidBytes {
		t.end = append([]byte(nil), t.end[len(t.end)-saidBytes:]...)
		t.cut = true
	}
	return len(p), nil
}

// lines are the last lines that hold something, each cut to the width a terminal shows well.
func (t *tail) lines() string {
	end, cut := t.end, t.cut
	if len(end) > saidBytes {
		end, cut = end[len(end)-saidBytes:], true
	}
	all := strings.Split(string(end), "\n")
	if cut {
		// The first piece is the rest of a line whose start is gone.
		all = all[1:]
	}
	var kept []string
	for _, line := range all {
		// A program that draws its progress writes over one line again and again: its last state counts.
		line = strings.TrimRight(line, "\r")
		if at := strings.LastIndex(line, "\r"); at >= 0 {
			line = line[at+1:]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if letters := []rune(line); len(letters) > saidWidth {
			line = string(letters[:saidWidth-1]) + "…"
		}
		kept = append(kept, line)
	}
	if len(kept) > saidLines {
		kept = kept[len(kept)-saidLines:]
	}
	return strings.Join(kept, "\n")
}
