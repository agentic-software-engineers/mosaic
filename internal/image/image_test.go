package image_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"testing"

	"github.com/agentic-software-engineers/mosaic/internal/command"
	"github.com/agentic-software-engineers/mosaic/internal/commandtest"
	"github.com/agentic-software-engineers/mosaic/internal/fault"
	"github.com/agentic-software-engineers/mosaic/internal/image"
	"github.com/agentic-software-engineers/mosaic/internal/stack"
)

// inspect and build are the starts of the two commands of Docker the image is made sure of with.
const (
	inspect = "docker image inspect"
	build   = "docker build"
)

func TestNameIsTheStackWithTheFingerprintOfItsFiles(t *testing.T) {
	first, err1 := image.Name("laravel-php")
	second, err2 := image.Name("laravel-php")

	if err1 != nil || err2 != nil || first != second || !regexp.MustCompile(`^mosaic-laravel-php:[0-9a-f]{12}$`).MatchString(first) {
		t.Errorf("Name = %q, %v and %q, %v, want mosaic-laravel-php with the same fingerprint twice", first, err1, second, err2)
	}
}

func TestNameNeedsAStackMosaicBringsAlong(t *testing.T) {
	_, missing := image.Name("rust")
	_, wrong := image.Name("--tag")

	if !errors.Is(missing, stack.ErrNoStack) || !errors.Is(wrong, stack.ErrName) {
		t.Errorf("Name = %v for rust and %v for --tag, want %v and %v", missing, wrong, stack.ErrNoStack, stack.ErrName)
	}
}

func TestEnsureBuildsNothingWhenTheImageIsThere(t *testing.T) {
	docker := &commandtest.Fake{}
	want, _ := image.Name("laravel-php")

	name, built, err := image.Ensure(t.Context(), docker, "laravel-php")

	if err != nil || built || name != want {
		t.Errorf("Ensure = %q, built %v, %v, want %q found and nothing built", name, built, err, want)
	}
	if calls := []string{inspect + " --format {{.Id}} " + want}; !reflect.DeepEqual(docker.Calls, calls) {
		t.Errorf("the commands were %v, want %v", docker.Calls, calls)
	}
}

func TestEnsureBuildsAMissingImageFromTheFilesInTheProgram(t *testing.T) {
	docker := &commandtest.Fake{}
	docker.On(inspect, commandtest.Fail(1))
	want, _ := image.Name("laravel-php")
	folder, found := "", []string{}
	docker.On(build, func(_ context.Context, c command.Command) error {
		folder = c.Args[len(c.Args)-1]
		// What Docker finds in the folder while it builds.
		for _, file := range []string{"Dockerfile", "mosaic", "stack.json", "lay/compose.yaml"} {
			if info, err := os.Stat(filepath.Join(folder, file)); err == nil && info.Mode().IsRegular() {
				found = append(found, file)
			}
		}
		return nil
	})

	name, built, err := image.Ensure(t.Context(), docker, "laravel-php")

	if err != nil || !built || name != want {
		t.Fatalf("Ensure = %q, built %v, %v, want %q built", name, built, err, want)
	}
	if calls := []string{inspect + " --format {{.Id}} " + want, build + " --tag " + want + " " + folder}; !reflect.DeepEqual(docker.Calls, calls) {
		t.Errorf("the commands were %v, want %v", docker.Calls, calls)
	}
	if len(found) != 4 {
		t.Errorf("while Docker built, the folder held %v, want all files of the stack", found)
	}
	if _, err := os.Stat(folder); !os.IsNotExist(err) {
		t.Errorf("the folder %s gives %v after the build, want it removed", folder, err)
	}
}

func TestEnsureRemovesTheUnpackedFilesAlsoWhenTheBuildFails(t *testing.T) {
	docker := &commandtest.Fake{}
	docker.On(inspect, commandtest.Fail(1))
	folder := ""
	docker.On(build, func(ctx context.Context, c command.Command) error {
		folder = c.Args[len(c.Args)-1]
		return commandtest.Fail(17)(ctx, c)
	})

	name, built, err := image.Ensure(t.Context(), docker, "laravel-php")

	if command.Code(err) != 17 || built || name != "" {
		t.Errorf("Ensure = %q, built %v, %v, want the exit code 17 of the build and no image", name, built, err)
	}
	if _, err := os.Stat(folder); folder == "" || !os.IsNotExist(err) {
		t.Errorf("the folder %q gives %v after the failed build, want it removed", folder, err)
	}
}

func TestEnsureBuildsNothingWhenItCannotAskForTheImage(t *testing.T) {
	answers := map[string]commandtest.Answer{
		"an exit code that is neither found nor missing": commandtest.Fail(125),
		"a Docker that cannot be started":                func(context.Context, command.Command) error { return os.ErrNotExist },
	}
	for name, answer := range answers {
		docker := &commandtest.Fake{}
		docker.On(inspect, answer)

		_, built, err := image.Ensure(t.Context(), docker, "laravel-php")

		if err == nil || built || len(docker.Calls) != 1 {
			t.Errorf("%s: Ensure = built %v, %v after the commands %v, want an error and no build", name, built, err, docker.Calls)
		}
	}
}

func TestEnsureNeedsAStackMosaicBringsAlong(t *testing.T) {
	docker := &commandtest.Fake{}

	_, _, err := image.Ensure(t.Context(), docker, "rust")

	if !errors.Is(err, stack.ErrNoStack) || len(docker.Calls) != 0 {
		t.Errorf("Ensure = %v after the commands %v, want %v and no command", err, docker.Calls, stack.ErrNoStack)
	}
}

func TestCheckDockerAsksDockerForItsVersion(t *testing.T) {
	docker := &commandtest.Fake{}

	err := image.CheckDocker(t.Context(), docker)

	if calls := []string{"docker version --format {{.Server.Version}}"}; err != nil || !reflect.DeepEqual(docker.Calls, calls) {
		t.Errorf("CheckDocker = %v after the commands %v, want no error after %v", err, docker.Calls, calls)
	}
}

func TestCheckDockerNamesADockerThatDoesNotAnswer(t *testing.T) {
	answers := map[string]commandtest.Answer{
		"a Docker that is not running":   commandtest.Fail(1),
		"a Docker that is not installed": func(context.Context, command.Command) error { return os.ErrNotExist },
	}
	for name, answer := range answers {
		docker := &commandtest.Fake{}
		docker.On("docker version", answer)

		err := image.CheckDocker(t.Context(), docker)

		if !errors.Is(err, image.ErrDocker) || !errors.Is(err, fault.ErrUnavailable) {
			t.Errorf("%s: CheckDocker = %v, want %v, of the kind %v", name, err, image.ErrDocker, fault.ErrUnavailable)
		}
	}
}

func TestCheckDockerHandsBackAStopAsAStop(t *testing.T) {
	docker := &commandtest.Fake{}
	ctx, stop := context.WithCancel(t.Context())
	docker.On("docker version", func(ctx context.Context, _ command.Command) error {
		stop()
		return ctx.Err()
	})

	err := image.CheckDocker(ctx, docker)

	if !errors.Is(err, context.Canceled) || errors.Is(err, image.ErrDocker) {
		t.Errorf("CheckDocker = %v, want the stop and no word about a Docker that does not answer", err)
	}
}
