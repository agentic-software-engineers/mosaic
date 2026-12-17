package agent_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/agent"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
)

func TestNamesListsTheAgentsMosaicHasAWayTo(t *testing.T) {
	names := agent.Names()

	if want := []string{"claude"}; !reflect.DeepEqual(names, want) {
		t.Errorf("Names = %v, want %v", names, want)
	}
	// The list handed out is a copy: changing it adds no agent.
	names[0] = "codex"
	if _, err := agent.Of("codex"); !errors.Is(err, agent.ErrNoAgent) {
		t.Errorf("Of = %v after the handed-out list was changed, want %v", err, agent.ErrNoAgent)
	}
}

func TestOfFindsAnAgentByItsName(t *testing.T) {
	a, err := agent.Of("claude")

	if err != nil || a.Name != "claude" {
		t.Errorf("Of = the agent %q, %v, want claude", a.Name, err)
	}
}

func TestOfRefusesWhatIsNoAgentAndNamesTheAgents(t *testing.T) {
	for _, name := range []string{"", "codex", "Claude", "claude code", "claude-fable-5-2", "--print"} {
		_, err := agent.Of(name)

		if want := "no such agent (the agents are claude)"; !errors.Is(err, agent.ErrNoAgent) || err.Error() != want {
			t.Errorf("name %q: Of = %v, want %q", name, err, want)
		}
	}
}

func TestTheErrorOfAnAgentIsOfTheKindInvalid(t *testing.T) {
	if !errors.Is(agent.ErrNoAgent, fault.ErrInvalid) {
		t.Errorf("%q is not of the kind %q", agent.ErrNoAgent, fault.ErrInvalid)
	}
}
