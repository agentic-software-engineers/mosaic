// Package ports finds free ports for the services of a project.
package ports

import (
	"context"
	"math/rand/v2"
	"net"
	"slices"
	"strconv"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

// ErrCount is the error for a count of ports outside 0 to 50.
var ErrCount = fault.Invalid("0 to 50 ports can be asked for at once")

// ErrNone is the error for a range that has too few free ports left.
var ErrNone = fault.Busy("too few free ports between 10000 and 15000")

const (
	// host is the address of this machine the services of a project answer on.
	host = "127.0.0.1"
	// lowest and highest are the range the ports come from.
	lowest  = 10000
	highest = 15000
	// maxCount is the highest count of ports one call hands out.
	maxCount = 50
)

// Free picks the given count of ports of the range that no program listens on and that are not among the taken
// ones.
func Free(ctx context.Context, count int, taken []int) ([]int, error) {
	if count < 0 || count > maxCount {
		return nil, ErrCount
	}
	found := make([]int, 0, count)
	// Every port of the range gets its turn, in an order of chance.
	for _, offset := range rand.Perm(highest - lowest + 1) { //nolint:gosec // G404: which port a project gets is no secret
		if len(found) == count {
			break
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		port := lowest + offset
		if slices.Contains(taken, port) || busy(ctx, port) {
			continue
		}
		found = append(found, port)
	}
	if len(found) < count {
		return nil, ErrNone
	}
	return found, nil
}

// busy reports whether a program listens on a port of this machine. It tries to listen there itself.
func busy(ctx context.Context, port int) bool {
	var config net.ListenConfig
	listener, err := config.Listen(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return true
	}
	_ = listener.Close()
	return false
}
