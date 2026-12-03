package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func gitCmd(t *testing.T, dir string, args ...string) {
	t.Helper()
	args = append([]string{"-C", dir, "-c", "user.name=test", "-c", "user.email=test@example.com"}, args...)
	if out, err := exec.CommandContext(t.Context(), "git", args...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func tempDir(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	return dir
}

func TestDefaultBranch(t *testing.T) {
	repo := tempDir(t)
	gitCmd(t, repo, "init", "--initial-branch=trunk")
	gitCmd(t, repo, "commit", "--allow-empty", "-m", "init")

	if got, err := DefaultBranch(t.Context(), repo); err != nil || got != "trunk" {
		t.Fatalf("DefaultBranch(no remote) = %q, %v; want trunk", got, err)
	}

	clone := filepath.Join(tempDir(t), "clone")
	gitCmd(t, repo, "clone", repo, clone)
	if got, err := DefaultBranch(t.Context(), clone); err != nil || got != "origin/trunk" {
		t.Fatalf("DefaultBranch(clone) = %q, %v; want origin/trunk", got, err)
	}
}

func TestWorktreeLifecycle(t *testing.T) {
	ctx := t.Context()
	repo := tempDir(t)
	gitCmd(t, repo, "init")
	gitCmd(t, repo, "commit", "--allow-empty", "-m", "init")
	base, err := DefaultBranch(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	if err := VerifyCommit(ctx, repo, "-x"); err == nil {
		t.Fatal("VerifyCommit accepted an option-like ref")
	}

	path := filepath.Join(tempDir(t), "ws", "everest")
	if err := AddWorktree(ctx, repo, path, "hangar/everest", base); err != nil {
		t.Fatal(err)
	}
	if exists, err := BranchExists(ctx, repo, "hangar/everest"); err != nil || !exists {
		t.Fatalf("BranchExists = %v, %v; want true", exists, err)
	}
	if top, err := TopLevel(ctx, path); err != nil || top != path {
		t.Fatalf("TopLevel(worktree) = %q, %v; want %q", top, err, path)
	}

	if dirty, err := IsDirty(ctx, path); err != nil || dirty {
		t.Fatalf("IsDirty(clean) = %v, %v", dirty, err)
	}
	if err := os.WriteFile(filepath.Join(path, "new.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dirty, err := IsDirty(ctx, path); err != nil || !dirty {
		t.Fatalf("IsDirty(untracked file) = %v, %v", dirty, err)
	}

	if err := RemoveWorktree(ctx, repo, path); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("worktree still on disk: %v", err)
	}
	if exists, _ := BranchExists(ctx, repo, "hangar/everest"); !exists {
		t.Fatal("RemoveWorktree deleted the branch")
	}
}
