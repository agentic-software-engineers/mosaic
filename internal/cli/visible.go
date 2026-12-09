package cli

import (
	"io"
	"slices"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// Visible is a writer that hands text on to another writer with its control characters made visible: an escape
// character arrives as the four characters \x1b and cannot steer a terminal. Line breaks and tabs stay.
func Visible(to io.Writer) io.Writer {
	return &visible{to: to}
}

type visible struct {
	to io.Writer
	// rest is the start of a character that the last Write ended in the middle of.
	rest []byte
}

func (v *visible) Write(text []byte) (int, error) {
	data := slices.Concat(v.rest, text)
	v.rest = nil
	shown := make([]byte, 0, len(data))
	for len(data) > 0 {
		if !utf8.FullRune(data) {
			v.rest = append(v.rest, data...)
			break
		}
		char, size := utf8.DecodeRune(data)
		// A byte that is no character, and a control character other than line break and tab.
		broken := char == utf8.RuneError && size == 1
		if broken || (unicode.IsControl(char) && char != '\n' && char != '\t') {
			quoted := strconv.QuoteToASCII(string(data[:size]))
			shown = append(shown, quoted[1:len(quoted)-1]...)
		} else {
			shown = append(shown, data[:size]...)
		}
		data = data[size:]
	}
	if _, err := v.to.Write(shown); err != nil {
		return 0, err
	}
	return len(text), nil
}
