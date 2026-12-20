package stack_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

func TestCheckTakesEveryStackMosaicBringsAlong(t *testing.T) {
	names := stack.Names()
	if !slices.Contains(names, "plain") || !slices.IsSorted(names) {
		t.Errorf("Names = %v, want the stacks in the order of their names, plain among them", names)
	}
	for _, name := range names {
		if err := stack.Check(name); err != nil {
			t.Errorf("Check = %v for the stack %q, want it taken", err, name)
		}
	}
}

func TestAProjectTakesTheNameOfEveryStack(t *testing.T) {
	for _, name := range stack.Names() {
		entry := project.Project{Name: "shop", Repo: "https://example.com/team/shop.git", Host: "github", Stack: name, Agent: "claude"}

		if err := entry.Check(); err != nil {
			t.Errorf("a project of the stack %s = %v, want it accepted", name, err)
		}
	}
}

func TestCheckNamesAStackThatIsMissing(t *testing.T) {
	err := stack.Check("rust")

	want := "no such stack: rust (the stacks are " + strings.Join(stack.Names(), ", ") + ")"
	if !errors.Is(err, stack.ErrNoStack) || err.Error() != want {
		t.Errorf("Check = %v, want %q", err, want)
	}
}

func TestCheckRefusesANameThatCannotNameAFolder(t *testing.T) {
	for _, name := range []string{"", "Plain", "../plain", "plain/Dockerfile", "-plain"} {
		if err := stack.Check(name); !errors.Is(err, stack.ErrName) {
			t.Errorf("name %q: Check = %v, want %v", name, err, stack.ErrName)
		}
	}
}

func TestEveryErrorOfAStackHasItsKind(t *testing.T) {
	kinds := map[error]error{
		stack.ErrNoStack: fault.ErrNotExist,
		stack.ErrName:    fault.ErrInvalid,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
	if err := stack.Check("rust"); !errors.Is(err, fault.ErrNotExist) {
		t.Errorf("Check of a missing stack = %v, want an error of the kind %q", err, fault.ErrNotExist)
	}
}

func TestFilesHoldWhatTheProgramReliesOnInEveryStack(t *testing.T) {
	for _, name := range stack.Names() {
		files, err := stack.Files(name)
		if err != nil {
			t.Fatalf("Files = %v", err)
		}
		// The Dockerfile of the image, the services, and the script mosaic with the check of the stack.
		for _, file := range []string{"Dockerfile", "compose.yaml", "mosaic"} {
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

func TestTheServicesOfEveryStackTakeTheValuesOfTheProgram(t *testing.T) {
	for _, name := range stack.Names() {
		files, err := stack.Files(name)
		if err != nil {
			t.Fatalf("Files = %v", err)
		}
		services, err := fs.ReadFile(files, "compose.yaml")
		if err != nil {
			t.Fatalf("the services of %s give %v", name, err)
		}
		// What the program writes into stack/.env for every stack: no stack names an image or a time of its own.
		for _, value := range []string{"${MOSAIC_IMAGE", "${MOSAIC_AUTHOR_NAME", "${MOSAIC_AUTHOR_EMAIL", "${MOSAIC_LIFETIME"} {
			if !strings.Contains(string(services), value) {
				t.Errorf("the services of the stack %s do not read %s}", name, value)
			}
		}
	}
}

func TestFilesOfOneStackHoldNoOtherStack(t *testing.T) {
	files, err := stack.Files("plain")
	if err != nil {
		t.Fatalf("Files = %v", err)
	}

	_, inside := fs.Stat(files, "compose.yaml")
	_, outside := fs.Stat(files, "plain/compose.yaml")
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
