package git

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var ErrNotRepo = errors.New("not a git repository")

func TopLevel(ctx context.Context, dir string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		if exit, ok := errors.AsType[*exec.ExitError](err); ok {
			return "", fmt.Errorf("%w: %s", ErrNotRepo, strings.TrimSpace(string(exit.Stderr)))
		}

		return "", err
	}

	return filepath.Clean(filepath.FromSlash(strings.TrimSpace(string(out)))), nil
}

func DefaultBranch(ctx context.Context, repo string) (string, error) {
	if ref, err := run(ctx, repo, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return ref, nil
	}

	return run(ctx, repo, "symbolic-ref", "--quiet", "--short", "HEAD")
}

func VerifyCommit(ctx context.Context, repo, ref string) error {
	_, err := run(ctx, repo, "rev-parse", "--verify", "--quiet", "--end-of-options", ref+"^{commit}")

	return err
}

func BranchExists(ctx context.Context, repo, branch string) (bool, error) {
	err := exec.CommandContext(ctx, "git", "-C", repo, "show-ref", "--verify", "--quiet", "refs/heads/"+branch).Run()
	if _, ok := errors.AsType[*exec.ExitError](err); ok {
		return false, nil
	}

	return err == nil, err
}

func AddWorktree(ctx context.Context, repo, path, branch, base string) error {
	if runtime.GOOS == "windows" {
		if _, err := run(ctx, repo, "config", "core.longpaths", "true"); err != nil {
			return err
		}
	}

	_, err := run(ctx, repo, "worktree", "add", "--no-track", "-b", branch, path, base)

	return err
}

func RemoveWorktree(ctx context.Context, repo, path string) error {
	_, err := run(ctx, repo, "worktree", "remove", "--force", path)

	return err
}

func PruneWorktrees(ctx context.Context, repo string) error {
	_, err := run(ctx, repo, "worktree", "prune")

	return err
}

func IsDirty(ctx context.Context, dir string) (bool, error) {
	out, err := run(ctx, dir, "status", "--porcelain")

	return out != "", err
}

func run(ctx context.Context, dir string, args ...string) (string, error) {
	out, err := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...).Output() //nolint:gosec // fixed binary, arguments passed without a shell
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return "", fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(exit.Stderr)))
	}

	return strings.TrimSpace(string(out)), err
}
