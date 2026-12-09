package run_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/project"
	"github.com/agentic-software-engineers/mosaic/internal/run"
	"github.com/agentic-software-engineers/mosaic/internal/store"
)

func TestLockRefusesASecondRunUntilTheFirstGivesTheProjectFree(t *testing.T) {
	s, _ := notes(t)
	unlock, err := run.Lock(s, "shop")
	if err != nil {
		t.Fatalf("Lock = %v", err)
	}

	_, second := run.Lock(s, "shop")
	freed := unlock()
	again, third := run.Lock(s, "shop")

	if !errors.Is(second, run.ErrBusy) || second.Error() != "a run of this project is going: shop" {
		t.Errorf("Lock = %v while the project is taken, want %q", second, "a run of this project is going: shop")
	}
	if freed != nil || third != nil {
		t.Fatalf("unlock = %v and Lock = %v after it, want the project free again", freed, third)
	}
	if err := again(); err != nil {
		t.Errorf("unlock = %v", err)
	}
}

func TestLockOfOneProjectLeavesTheOthersFree(t *testing.T) {
	s, _ := notes(t)
	if err := project.Save(s, project.Project{Name: "blog", Repo: "https://example.com/team/blog.git", Stack: "laravel-php"}); err != nil {
		t.Fatalf("project.Save = %v", err)
	}
	shop, err := run.Lock(s, "shop")
	if err != nil {
		t.Fatalf("Lock = %v", err)
	}

	blog, err := run.Lock(s, "blog")

	if err != nil {
		t.Fatalf("Lock = %v for blog while shop is taken, want blog free", err)
	}
	if err := errors.Join(shop(), blog()); err != nil {
		t.Errorf("unlock = %v", err)
	}
}

func TestLockIsFreeAgainWhenItsProgramEndsWithoutGivingItFree(t *testing.T) {
	// The second program: takes the project and ends.
	if root := os.Getenv("MOSAIC_TEST_LOCK"); root != "" {
		if _, err := run.Lock(store.Open(root), "shop"); err != nil {
			t.Fatalf("Lock = %v", err)
		}
		return
	}
	s, root := notes(t)
	t.Setenv("MOSAIC_TEST_LOCK", root)
	again := command.Command{Name: os.Args[0], Args: []string{"-test.run=^" + t.Name() + "$"}}
	if err := (command.System{}).Run(t.Context(), again); err != nil {
		t.Fatalf("the second program = %v", err)
	}

	unlock, err := run.Lock(s, "shop")

	if err != nil {
		t.Fatalf("Lock = %v after the program that held it ended, want the project free", err)
	}
	if err := unlock(); err != nil {
		t.Errorf("unlock = %v", err)
	}
}

func TestLockNeedsAProjectTheStoreHolds(t *testing.T) {
	s, root := notes(t)

	_, missing := run.Lock(s, "blog")
	_, named := run.Lock(s, "../shop")

	_, stat := os.Stat(filepath.Join(root, "projects", "blog"))
	if !errors.Is(missing, project.ErrNoProject) || !os.IsNotExist(stat) {
		t.Errorf("Lock = %v and the folder of blog gives %v, want %v and no folder", missing, stat, project.ErrNoProject)
	}
	if !errors.Is(named, project.ErrName) {
		t.Errorf("Lock = %v, want %v", named, project.ErrName)
	}
}

func TestABusyProjectIsOfTheKindBusy(t *testing.T) {
	if !errors.Is(run.ErrBusy, fault.ErrBusy) {
		t.Errorf("%q is not of the kind %q", run.ErrBusy, fault.ErrBusy)
	}
}
