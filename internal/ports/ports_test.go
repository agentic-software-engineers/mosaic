package ports_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strconv"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/ports"
)

// allBut lists every port of the range except the given ones.
func allBut(free ...int) []int {
	var taken []int
	for port := 10000; port <= 15000; port++ {
		if !slices.Contains(free, port) {
			taken = append(taken, port)
		}
	}
	return taken
}

// pick finds ports that are free right now, for a test to work with.
func pick(t *testing.T, count int) []int {
	t.Helper()
	found, err := ports.Free(t.Context(), count, nil)
	if err != nil {
		t.Fatalf("Free = %v", err)
	}
	return found
}

func TestFreeHandsOutDifferentPortsOfTheRange(t *testing.T) {
	found, err := ports.Free(t.Context(), 4, nil)

	slices.Sort(found)
	if err != nil || len(slices.Compact(found)) != 4 || found[0] < 10000 || found[3] > 15000 {
		t.Errorf("Free = %v, %v, want four different ports between 10000 and 15000", found, err)
	}
}

func TestFreeHandsOutNoPortThatIsTaken(t *testing.T) {
	left := pick(t, 2)

	found, err := ports.Free(t.Context(), 2, allBut(left...))

	slices.Sort(found)
	slices.Sort(left)
	if err != nil || !slices.Equal(found, left) {
		t.Errorf("Free = %v, %v, want the two ports that are not taken: %v", found, err, left)
	}
}

func TestFreeHandsOutNoPortAProgramListensOn(t *testing.T) {
	port := pick(t, 1)[0]
	var config net.ListenConfig
	listener, err := config.Listen(t.Context(), "tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		t.Fatal(err)
	}

	_, listening := ports.Free(t.Context(), 1, allBut(port))
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	found, silent := ports.Free(t.Context(), 1, allBut(port))

	if !errors.Is(listening, ports.ErrNone) {
		t.Errorf("Free = %v while a program listens on the only port left, want %v", listening, ports.ErrNone)
	}
	if silent != nil || !slices.Equal(found, []int{port}) {
		t.Errorf("Free = %v, %v once nobody listens, want the port %d", found, silent, port)
	}
}

func TestFreeHandsOutNoPartOfWhatWasAskedFor(t *testing.T) {
	left := pick(t, 1)

	found, err := ports.Free(t.Context(), 2, allBut(left...))

	if !errors.Is(err, ports.ErrNone) || len(found) != 0 {
		t.Errorf("Free = %v, %v with one port left for two, want %v and no port", found, err, ports.ErrNone)
	}
}

func TestFreeOfNoPortsIsAnEmptyList(t *testing.T) {
	found, err := ports.Free(t.Context(), 0, nil)

	if err != nil || len(found) != 0 {
		t.Errorf("Free = %v, %v, want no ports and no error", found, err)
	}
}

func TestFreeLimitsTheCount(t *testing.T) {
	_, negative := ports.Free(t.Context(), -1, nil)
	_, tooMany := ports.Free(t.Context(), 51, nil)
	most, err := ports.Free(t.Context(), 50, nil)

	if !errors.Is(negative, ports.ErrCount) || !errors.Is(tooMany, ports.ErrCount) {
		t.Errorf("Free = %v for -1 and %v for 51, want %v for both", negative, tooMany, ports.ErrCount)
	}
	if err != nil || len(most) != 50 {
		t.Errorf("Free = %d ports, %v, want 50", len(most), err)
	}
}

func TestFreeEndsWhenMosaicIsStopped(t *testing.T) {
	ctx, stop := context.WithCancel(t.Context())
	stop()

	found, err := ports.Free(ctx, 1, nil)

	if !errors.Is(err, context.Canceled) || len(found) != 0 {
		t.Errorf("Free = %v, %v, want %v and no port", found, err, context.Canceled)
	}
}

func TestEveryErrorOfThePortsHasItsKind(t *testing.T) {
	if !errors.Is(ports.ErrCount, fault.ErrInvalid) || !errors.Is(ports.ErrNone, fault.ErrBusy) {
		t.Errorf("%q and %q are not of the kinds %q and %q", ports.ErrCount, ports.ErrNone, fault.ErrInvalid, fault.ErrBusy)
	}
}
