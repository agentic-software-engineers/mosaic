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
	"github.com/agentic-software-engineers/mosaic/internal/storetest"
)

func TestLockRefusesASecondRunUntilTheFirstGivesTheProjectFree(t *testing.T) {
	s := storetest.WithIssue(t)
	unlock, err := run.Lock(s, "shop")
	if err != nil {
		t.Fatalf("Lock = %v", err)
	}

	_, second := run.Lock(s, "shop")
	freed := unlock()
	again, third := run.Lock(s, "shop")

	if !errors.Is(second, run.ErrBusy) || second.Error() != "this project is being worked on: shop" {
		t.Errorf("Lock = %v while the project is taken, want %q", second, "this project is being worked on: shop")
	}
	if freed != nil || third != nil {
		t.Fatalf("unlock = %v and Lock = %v after it, want the project free again", freed, third)
	}
	if err := again(); err != nil {
		t.Errorf("unlock = %v", err)
	}
}

func TestLockOfOneProjectLeavesTheOthersFree(t *testing.T) {
	s := storetest.WithIssue(t)
	if err := project.Save(s, project.Project{Name: "blog", Repo: "https://example.com/team/blog.git", Host: "github", Stack: "plain", Agent: "claude"}); err != nil {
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
	s := storetest.WithIssue(t)
	root := s.Path()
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

func TestLockTakesAProjectThatIsNotSavedYet(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)

	unlock, err := run.Lock(s, "blog")
	_, second := run.Lock(s, "blog")

	if err != nil || !errors.Is(second, run.ErrBusy) {
		t.Fatalf("Lock = %v and then %v, want the project taken and the second refused with %v", err, second, run.ErrBusy)
	}
	if err := unlock(); err != nil {
		t.Errorf("unlock = %v", err)
	}
	// The lock lies beside the work folders and makes no project: the name blog stays free.
	_, lock := os.Stat(filepath.Join(root, "work", "blog.lock"))
	_, held := project.Read(s, "blog")
	if lock != nil || !errors.Is(held, project.ErrNoProject) {
		t.Errorf("the lock file gives %v and the project %v, want the file there and %v", lock, held, project.ErrNoProject)
	}
}

func TestLockRefusesANameThatCannotNameAFolder(t *testing.T) {
	root := t.TempDir()
	s := store.Open(root)
	for _, name := range []string{"", "../shop", "shop/x", "Shop", "shop.lock"} {
		_, err := run.Lock(s, name)

		if !errors.Is(err, project.ErrName) {
			t.Errorf("name %q: Lock = %v, want %v", name, err, project.ErrName)
		}
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("the store holds %d entries, want nothing written", len(entries))
	}
}

func TestABusyProjectIsOfTheKindBusy(t *testing.T) {
	if !errors.Is(run.ErrBusy, fault.ErrBusy) {
		t.Errorf("%q is not of the kind %q", run.ErrBusy, fault.ErrBusy)
	}
}
