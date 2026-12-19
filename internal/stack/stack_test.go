package stack_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// shop is a stack as the tests check it, with one option.
func shop() stack.Stack {
	return stack.Stack{
		Name: "shop-stack",
		Options: map[string]stack.Option{
			"kit": {Default: "react", Values: []string{"react", "blank"}},
		},
	}
}

// numbered lists the given count of different names: a000, a001 and so on.
func numbered(count int) []string {
	names := make([]string, count)
	for i := range names {
		names[i] = fmt.Sprintf("a%03d", i)
	}
	return names
}

func TestPlainIsReadWithoutOptions(t *testing.T) {
	got, err := stack.Read("plain")

	if want := (stack.Stack{Name: "plain"}); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("Read = %+v, %v, want %+v", got, err, want)
	}
}

func TestEveryStackMosaicBringsAlongCanBeRead(t *testing.T) {
	names := stack.Names()
	if !slices.Contains(names, "plain") || !slices.IsSorted(names) {
		t.Errorf("Names = %v, want the stacks in the order of their names, plain among them", names)
	}
	for _, name := range names {
		if read, err := stack.Read(name); err != nil || read.Name != name {
			t.Errorf("Read = the stack %q, %v, want the stack %q", read.Name, err, name)
		}
	}
}

func TestAProjectTakesWhatAStackNames(t *testing.T) {
	for _, name := range stack.Names() {
		read, err := stack.Read(name)
		if err != nil {
			t.Fatalf("Read = %v", err)
		}
		options, err := read.Fill(nil)
		if err != nil {
			t.Fatalf("Fill = %v", err)
		}
		entry := project.Project{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: name, Agent: "claude", Options: options}

		if err := entry.Check(); err != nil {
			t.Errorf("a project of the stack %s = %v, want it accepted", name, err)
		}
	}
}

func TestReadNamesAStackThatIsMissing(t *testing.T) {
	_, err := stack.Read("rust")

	want := "no such stack: rust (the stacks are " + strings.Join(stack.Names(), ", ") + ")"
	if !errors.Is(err, stack.ErrNoStack) || err.Error() != want {
		t.Errorf("Read = %v, want %q", err, want)
	}
}

func TestReadRefusesANameThatCannotNameAFolder(t *testing.T) {
	for _, name := range []string{"", "Plain", "../plain", "plain/stack.json", "-plain"} {
		if _, err := stack.Read(name); !errors.Is(err, stack.ErrName) {
			t.Errorf("name %q: Read = %v, want %v", name, err, stack.ErrName)
		}
	}
}

func TestCheckRefusesWhatAProjectCannotTake(t *testing.T) {
	option := func(o stack.Option) func(*stack.Stack) {
		return func(s *stack.Stack) { s.Options["kit"] = o }
	}
	cases := []struct {
		name   string
		change func(*stack.Stack)
		want   error
	}{
		{"no name", func(s *stack.Stack) { s.Name = "" }, stack.ErrName},
		{"a name with a capital", func(s *stack.Stack) { s.Name = "Shop" }, stack.ErrName},
		{"51 options", func(s *stack.Stack) {
			for _, name := range numbered(51) {
				s.Options[name] = stack.Option{Default: "on", Values: []string{"on"}}
			}
		}, stack.ErrOptions},
		{"an option with a capital", func(s *stack.Stack) { s.Options["Kit"] = s.Options["kit"] }, stack.ErrOptions},
		{"an option without values", option(stack.Option{Default: "react"}), stack.ErrOptions},
		{"an option with 51 values", option(stack.Option{Default: "a000", Values: numbered(51)}), stack.ErrOptions},
		{"a value named twice", option(stack.Option{Default: "react", Values: []string{"react", "react"}}), stack.ErrOptions},
		{"a value with a space", option(stack.Option{Default: "react", Values: []string{"react", "no kit"}}), stack.ErrOptions},
		{"a value that starts with a hyphen", option(stack.Option{Default: "react", Values: []string{"react", "--force"}}), stack.ErrOptions},
		{"a default that is none of the values", option(stack.Option{Default: "vue", Values: []string{"react", "blank"}}), stack.ErrOptions},
		{"no default", option(stack.Option{Values: []string{"react", "blank"}}), stack.ErrOptions},
	}
	for _, c := range cases {
		entry := shop()
		c.change(&entry)

		if err := entry.Check(); !errors.Is(err, c.want) {
			t.Errorf("%s: Check = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestCheckTakesTheSmallestAndTheLargestStack(t *testing.T) {
	smallest := stack.Stack{Name: "a"}
	largest := stack.Stack{Name: "a" + strings.Repeat("b", 39), Options: map[string]stack.Option{}}
	for _, name := range numbered(50) {
		largest.Options[name] = stack.Option{Default: "a049", Values: numbered(50)}
	}

	if small, large := smallest.Check(), largest.Check(); small != nil || large != nil {
		t.Errorf("Check = %v for a stack with a name only and %v for the largest, want both accepted", small, large)
	}
}

func TestFillSetsTheDefaultOfAnOptionThatIsNotGiven(t *testing.T) {
	filled, err := shop().Fill(nil)

	if want := map[string]string{"kit": "react"}; err != nil || !reflect.DeepEqual(filled, want) {
		t.Errorf("Fill = %v, %v, want %v", filled, err, want)
	}
}

func TestFillKeepsAGivenValueAndLeavesTheGivenListAsItIs(t *testing.T) {
	entry := shop()
	entry.Options["database"] = stack.Option{Default: "postgres", Values: []string{"postgres", "sqlite"}}
	given := map[string]string{"kit": "blank"}

	filled, err := entry.Fill(given)

	want := map[string]string{"kit": "blank", "database": "postgres"}
	if err != nil || !reflect.DeepEqual(filled, want) {
		t.Errorf("Fill = %v, %v, want %v", filled, err, want)
	}
	if !reflect.DeepEqual(given, map[string]string{"kit": "blank"}) {
		t.Errorf("the given options are now %v, want them unchanged", given)
	}
}

func TestFillRefusesAnOptionTheStackDoesNotHave(t *testing.T) {
	_, some := shop().Fill(map[string]string{"kitt": "react"})
	_, none := stack.Stack{Name: "plain"}.Fill(map[string]string{"kit": "react"})

	if want := `the stack has no such option: "kitt" (its options: kit)`; !errors.Is(some, stack.ErrOption) || some.Error() != want {
		t.Errorf("Fill = %v, want %q", some, want)
	}
	if want := `the stack has no such option: "kit" (its options: none)`; !errors.Is(none, stack.ErrOption) || none.Error() != want {
		t.Errorf("Fill = %v, want %q", none, want)
	}
}

func TestFillRefusesAValueTheOptionDoesNotTake(t *testing.T) {
	filled, err := shop().Fill(map[string]string{"kit": "--force"})

	want := `the option does not take this value: kit "--force" (its values: react, blank)`
	if !errors.Is(err, stack.ErrValue) || err.Error() != want || filled != nil {
		t.Errorf("Fill = %v, %v, want %q and no options", filled, err, want)
	}
}

func TestFillOfAStackWithoutOptionsIsEmpty(t *testing.T) {
	filled, err := stack.Stack{Name: "plain"}.Fill(nil)

	if err != nil || len(filled) != 0 {
		t.Errorf("Fill = %v, %v, want no options and no error", filled, err)
	}
}

func TestEveryErrorOfAStackHasItsKind(t *testing.T) {
	kinds := map[error]error{
		stack.ErrNoStack: fault.ErrNotExist,
		stack.ErrName:    fault.ErrInvalid,
		stack.ErrOptions: fault.ErrInvalid,
		stack.ErrOption:  fault.ErrInvalid,
		stack.ErrValue:   fault.ErrInvalid,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
	if _, err := stack.Read("rust"); !errors.Is(err, fault.ErrNotExist) {
		t.Errorf("Read of a missing stack = %v, want an error of the kind %q", err, fault.ErrNotExist)
	}
}

func TestFilesHoldWhatTheImageOfAStackIsBuiltFrom(t *testing.T) {
	for _, name := range stack.Names() {
		files, err := stack.Files(name)
		if err != nil {
			t.Fatalf("Files = %v", err)
		}
		// What the program relies on in every stack: its description, the Dockerfile at the top, the script mosaic.
		for _, file := range []string{"stack.json", "Dockerfile", "mosaic"} {
			if info, err := fs.Stat(files, file); err != nil || info.IsDir() || info.Size() == 0 {
				t.Errorf("the stack %s has the file %s: %v, want a file that is not empty", name, file, err)
			}
		}
	}
}

func TestTheSettingsOfClaudeCodeInPlainFixWhatARunWorksWith(t *testing.T) {
	files, err := stack.Files("plain")
	if err != nil {
		t.Fatalf("Files = %v", err)
	}
	content, err := fs.ReadFile(files, "claude/settings.json")
	if err != nil {
		t.Fatalf("the settings give %v", err)
	}
	var settings struct {
		Attribution   map[string]string            `json:"attribution"`
		Env           map[string]string            `json:"env"`
		Model         string                       `json:"model"`
		ModelSettings map[string]map[string]string `json:"modelSettings"`
	}

	err = json.Unmarshal(content, &settings)

	// An empty text switches the line off: a missing entry would leave the line Claude Code adds by itself.
	commit, hasCommit := settings.Attribution["commit"]
	pr, hasPR := settings.Attribution["pr"]
	if err != nil || !hasCommit || commit != "" || !hasPR || pr != "" {
		t.Errorf("the settings read %+v, %v, want an empty attribution for commits and for pull requests", settings, err)
	}
	if settings.Env["ENABLE_CLAUDEAI_MCP_SERVERS"] != "false" {
		t.Errorf("the settings read %+v, want the services of the claude.ai account switched off", settings)
	}
	// The model of a run is written down, so that it does not follow what the account takes by itself.
	if settings.Model != "opus" || settings.ModelSettings["claude-opus-5-5"]["effortLevel"] != "medium" {
		t.Errorf("the settings read %+v, want the model opus with a medium effort", settings)
	}
}

func TestFilesOfOneStackHoldNoOtherStack(t *testing.T) {
	files, err := stack.Files("plain")
	if err != nil {
		t.Fatalf("Files = %v", err)
	}

	_, inside := fs.Stat(files, "compose.yaml")
	_, outside := fs.Stat(files, "plain/stack.json")
	_, above := fs.Stat(files, "../stacks.go")

	if inside != nil || outside == nil || above == nil {
		t.Errorf("Stat = %v for a file of the stack, %v for the stack's own folder and %v for a file above, want only the first found", inside, outside, above)
	}
}

func TestFilesNeedAStackMosaicBringsAlong(t *testing.T) {
	_, missing := stack.Files("rust")
	_, wrong := stack.Files("../plain")

	if !errors.Is(missing, stack.ErrNoStack) || !errors.Is(wrong, stack.ErrName) {
		t.Errorf("Files = %v for rust and %v for ../plain, want %v and %v", missing, wrong, stack.ErrNoStack, stack.ErrName)
	}
}
