package fault_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

func TestEveryNewErrorHasItsTextAndItsKind(t *testing.T) {
	kinds := []error{fault.ErrFailed, fault.ErrNotExist, fault.ErrInvalid, fault.ErrExists, fault.ErrTooLarge, fault.ErrBusy, fault.ErrUnavailable}
	made := []error{
		fault.Failed("the repo is empty"),
		fault.NotExist("no such project"),
		fault.Invalid("a name has small letters"),
		fault.Exists("the issue has a document of this name"),
		fault.TooLarge("a document has at most 10 MB"),
		fault.Busy("a run of this project is going"),
		fault.Unavailable("Docker does not answer"),
	}
	for i, err := range made {
		for j, kind := range kinds {
			// Each error is of the kind at its own place in the list and of no other.
			if got, want := errors.Is(err, kind), i == j; got != want {
				t.Errorf("%q is of the kind %q: %v, want %v", err, kind, got, want)
			}
		}
	}
	if got := made[1].Error(); got != "no such project" {
		t.Errorf("Error() = %q, want the text the error was made with", got)
	}
}

func TestAnErrorKeepsItsKindWhenAnotherErrorWrapsIt(t *testing.T) {
	missing := fault.NotExist("no such project")

	wrapped := fmt.Errorf("%w: shop", missing)

	if !errors.Is(wrapped, missing) || !errors.Is(wrapped, fault.ErrNotExist) || wrapped.Error() != "no such project: shop" {
		t.Errorf("the wrapped error %q lost the error it wraps or its kind", wrapped)
	}
}

func TestTwoErrorsOfTheSameTextAreNotTheSameError(t *testing.T) {
	one, other := fault.Invalid("wrong"), fault.Invalid("wrong")

	if errors.Is(one, other) {
		t.Error("two errors made apart count as the same error")
	}
}
