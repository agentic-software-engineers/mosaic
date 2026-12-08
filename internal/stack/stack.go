// Package stack knows the stacks Mosaic brings along: what a stack is, the check of its values, and its description
// in the program.
package stack

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/stacks"
)

// ErrNoStack is the error for a stack Mosaic does not bring along.
var ErrNoStack = fault.NotExist("no such stack")

// ErrName is the error for a stack name that cannot name a folder.
var ErrName = fault.Invalid("a stack name starts with a small letter, has only small letters, digits and hyphens, and at most 40 characters")

// ErrPorts is the error for ports of a stack that a project cannot take.
var ErrPorts = fault.Invalid("a stack names at most 50 ports, each once, with small letters, digits and underscores")

// ErrOptions is the error for options of a stack that a project cannot take.
var ErrOptions = fault.Invalid("a stack has at most 50 options, each with a name of small letters, digits and underscores, with 1 to 50 values, each once, and with a default that is one of the values")

// Option is a choice a project makes within its stack.
type Option struct {
	// Default is the value of a project that names none.
	Default string `json:"default"`
	// Values lists every value the option can have.
	Values []string `json:"values"`
}

// ErrOption is the error for an option the stack does not have.
var ErrOption = fault.Invalid("the stack has no such option")

// ErrValue is the error for a value that is none of the values of its option.
var ErrValue = fault.Invalid("the option does not take this value")

// Stack is what a project is made of, such as Laravel with PHP.
type Stack struct {
	// Name is the name of the stack's folder. It is not in the description.
	Name string `json:"-"`
	// Ports names the ports every project of the stack gets.
	Ports   []string          `json:"ports"`
	Options map[string]Option `json:"options"`
}

// Check checks every value of a stack, by the rules a project has for the same values.
func (s Stack) Check() error {
	if !project.IsStackName(s.Name) {
		return ErrName
	}
	if len(s.Ports) > project.MaxEntries || !unique(s.Ports) {
		return ErrPorts
	}
	for _, name := range s.Ports {
		if !project.IsEntryName(name) {
			return ErrPorts
		}
	}
	if len(s.Options) > project.MaxEntries {
		return ErrOptions
	}
	for name, option := range s.Options {
		if !project.IsEntryName(name) || !option.valid() {
			return ErrOptions
		}
	}
	return nil
}

// Fill hands back the options of a project of the stack: the given ones, and the default for every option that is
// not given. An option the stack does not have and a value its option does not take are refused.
func (s Stack) Fill(given map[string]string) (map[string]string, error) {
	filled := make(map[string]string, len(s.Options))
	for _, name := range slices.Sorted(maps.Keys(given)) {
		option, known := s.Options[name]
		if !known {
			options := strings.Join(slices.Sorted(maps.Keys(s.Options)), ", ")
			if options == "" {
				options = "none"
			}
			return nil, fmt.Errorf("%w: %q (its options: %s)", ErrOption, name, options)
		}
		if !slices.Contains(option.Values, given[name]) {
			values := strings.Join(option.Values, ", ")
			return nil, fmt.Errorf("%w: %s %q (its values: %s)", ErrValue, name, given[name], values)
		}
		filled[name] = given[name]
	}
	for name, option := range s.Options {
		if _, named := filled[name]; !named {
			filled[name] = option.Default
		}
	}
	return filled, nil
}

// Read reads the stack of the given name from the program and checks it.
func Read(name string) (Stack, error) {
	if !project.IsStackName(name) {
		return Stack{}, ErrName
	}
	data, err := stacks.Files.ReadFile(path.Join(name, "stack.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return Stack{}, fmt.Errorf("%w: %s (the stacks are %s)", ErrNoStack, name, strings.Join(Names(), ", "))
	}
	if err != nil {
		return Stack{}, err
	}
	s := Stack{Name: name}
	decoder := json.NewDecoder(bytes.NewReader(data))
	// A word the description does not know is a typing error, such as port for ports.
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&s); err != nil {
		return Stack{}, fmt.Errorf("the description of the stack %s: %w", name, err)
	}
	if err := s.Check(); err != nil {
		return Stack{}, fmt.Errorf("the description of the stack %s: %w", name, err)
	}
	return s, nil
}

// Names lists the stacks Mosaic brings along, in the order of their names.
func Names() []string {
	// The folders of the stacks are part of the program: reading them does not fail.
	entries, _ := stacks.Files.ReadDir(".")
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// valid reports whether an option has 1 to 50 values, each once and each one a project takes, and a default among
// them.
func (o Option) valid() bool {
	if len(o.Values) == 0 || len(o.Values) > project.MaxEntries || !unique(o.Values) {
		return false
	}
	for _, value := range o.Values {
		if !project.IsOptionValue(value) {
			return false
		}
	}
	return slices.Contains(o.Values, o.Default)
}

// unique reports whether no text is in a list twice.
func unique(texts []string) bool {
	sorted := slices.Sorted(slices.Values(texts))
	return len(slices.Compact(sorted)) == len(texts)
}
