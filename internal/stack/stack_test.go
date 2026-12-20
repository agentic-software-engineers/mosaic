package stack_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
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
		entry := storetest.Shop()
		entry.Stack = name

		if err := entry.Check(); err != nil {
			t.Errorf("a project of the stack %s = %v, want it accepted", name, err)
		}
	}
}

func TestCheckNamesTheStacksForOneThatIsMissing(t *testing.T) {
	err := stack.Check("rust")

	want := "the stack of a project is one of: " + strings.Join(stack.Names(), ", ")
	if !errors.Is(err, stack.ErrNoStack) || err.Error() != want {
		t.Errorf("Check = %v, want %q", err, want)
	}
}

func TestCheckRefusesANameThatCannotNameAFolder(t *testing.T) {
	for _, name := range []string{"", "Plain", "../plain", "plain/Dockerfile", "-plain"} {
		if err := stack.Check(name); !errors.Is(err, project.ErrStack) {
			t.Errorf("name %q: Check = %v, want %v", name, err, project.ErrStack)
		}
	}
}

func TestEveryErrorOfAStackHasItsKind(t *testing.T) {
	kinds := map[error]error{
		stack.ErrNoStack: fault.ErrInvalid,
	}
	for err, kind := range kinds {
		if !errors.Is(err, kind) {
			t.Errorf("%q is not of the kind %q", err, kind)
		}
	}
	if err := stack.Check("rust"); !errors.Is(err, fault.ErrInvalid) {
		t.Errorf("Check of a missing stack = %v, want an error of the kind %q", err, fault.ErrInvalid)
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

func TestEveryStackKeepsTheCodeTheBundleAndTheIssueInFoldersOfTheirOwn(t *testing.T) {
	// The folders the program writes to in the app container: the stack makes them and starts the agent in the
	// one of the code.
	wants := map[string][]string{
		"Dockerfile":   {"mkdir -p /workspace/build /workspace/bundle /workspace/issue", "chown -R agent:agent /workspace", "\nWORKDIR /workspace/build\n"},
		"compose.yaml": {"working_dir: /workspace/build\n", "            - /workspace\n", "            - /tmp\n"},
		"mosaic":       {"[ -d /workspace/build/.git ]", "[ -w /workspace/build ]"},
	}
	for _, name := range stack.Names() {
		files, err := stack.Files(name)
		if err != nil {
			t.Fatalf("Files = %v", err)
		}
		for file, parts := range wants {
			content, err := fs.ReadFile(files, file)
			if err != nil {
				t.Fatalf("the file %s of %s gives %v", file, name, err)
			}
			for _, part := range parts {
				if !strings.Contains(string(content), part) {
					t.Errorf("the file %s of the stack %s lacks %q", file, name, part)
				}
			}
		}
	}
}

func TestTheImageOfEveryStackNamesOneVersionOfClaudeCodeAndProvesItIsThere(t *testing.T) {
	// The form Renovate looks for when it raises the version: its own line right above the version.
	version := regexp.MustCompile(`(?m)^# renovate: datasource=npm depName=@anthropic-ai/claude-code\nARG CLAUDE_CODE_VERSION=\d+\.\d+\.\d+$`)
	for _, name := range stack.Names() {
		files, err := stack.Files(name)
		if err != nil {
			t.Fatalf("Files = %v", err)
		}
		dockerfile, err := fs.ReadFile(files, "Dockerfile")
		if err != nil {
			t.Fatalf("the Dockerfile of %s gives %v", name, err)
		}
		text := string(dockerfile)
		if !version.MatchString(text) || !strings.Contains(text, `bash /tmp/install.sh "$CLAUDE_CODE_VERSION"`) {
			t.Errorf("the Dockerfile of the stack %s names no fixed version of Claude Code for its installer", name)
		}
		// A pipe into the shell hides a download that fails, and the build would go on without the agent.
		if strings.Contains(text, "| bash") || !strings.Contains(text, "&& claude --version") {
			t.Errorf("the Dockerfile of the stack %s does not end its build when Claude Code is missing", name)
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

	if !errors.Is(missing, stack.ErrNoStack) || !errors.Is(wrong, project.ErrStack) {
		t.Errorf("Files = %v for rust and %v for ../plain, want %v and %v", missing, wrong, stack.ErrNoStack, project.ErrStack)
	}
}
