package cli_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/cli"
)

func TestVisibleMakesControlCharactersVisible(t *testing.T) {
	cases := []struct {
		name, text, want string
	}{
		{"the escape character", "Notes\x1b[2J", `Notes\x1b[2J`},
		{"the bell", "Notes\a", `Notes\a`},
		{"a carriage return", "Hidden\rtext", `Hidden\rtext`},
		{"a backspace", "Notes\b", `Notes\b`},
		{"the delete character", "Notes\x7f", `Notes\x7f`},
		{"a control character of two bytes", "Notes\u009b2J", `Notes\u009b2J`},
		{"a byte that is no character", "Notes\xff", `Notes\xff`},
	}
	for _, c := range cases {
		var out bytes.Buffer

		_, err := cli.Visible(&out).Write([]byte(c.text))

		if err != nil || out.String() != c.want {
			t.Errorf("%s: Visible wrote %q, %v, want %q", c.name, out.String(), err, c.want)
		}
	}
}

func TestVisibleLeavesTextAsItIs(t *testing.T) {
	text := "✓ shop is added\n\tä ö ü ß – 日本語\n"
	var out bytes.Buffer

	written, err := cli.Visible(&out).Write([]byte(text))

	if err != nil || out.String() != text || written != len(text) {
		t.Errorf("Visible wrote %q, %d, %v, want the text unchanged", out.String(), written, err)
	}
}

func TestVisibleKeepsACharacterWholeThatComesInTwoParts(t *testing.T) {
	var out bytes.Buffer
	visible := cli.Visible(&out)

	// The two bytes of ä, then of the control character U+009B, each split over two calls.
	for _, part := range []string{"a\xc3", "\xa4b\xc2", "\x9bc"} {
		if _, err := visible.Write([]byte(part)); err != nil {
			t.Fatalf("Write = %v", err)
		}
	}

	if want := `aäb\u009bc`; out.String() != want {
		t.Errorf("Visible wrote %q, want %q", out.String(), want)
	}
}

func TestVisibleSaysItWroteWhatItWasGiven(t *testing.T) {
	var out bytes.Buffer

	written, err := cli.Visible(&out).Write([]byte("\x1b\x1b"))

	if err != nil || written != 2 || out.Len() != 8 {
		t.Errorf("Write = %d, %v with %d bytes handed on, want 2 for the two bytes given and 8 handed on", written, err, out.Len())
	}
}

// broken is a writer that takes nothing.
type broken struct{}

func (broken) Write([]byte) (int, error) {
	return 0, errors.ErrUnsupported
}

func TestVisibleHandsOnAFailureOfItsWriter(t *testing.T) {
	_, err := cli.Visible(broken{}).Write([]byte("Notes"))

	if !errors.Is(err, errors.ErrUnsupported) {
		t.Errorf("Write = %v, want the failure of the writer behind it", err)
	}
}
