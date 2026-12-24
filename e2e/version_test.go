package e2e

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVersionComesFromGitTag(t *testing.T) {
	t.Parallel()
	repo := newSourceRepo(t)

	t.Run("正式なタグ", func(t *testing.T) {
		repo.git(t, "tag", "v0.1.0")
		repo.expectVersion(t, "qry 0.1.0\n")
	})
	t.Run("タグより後の commit", func(t *testing.T) {
		repo.git(t, "commit", "--quiet", "--allow-empty", "-m", "next")
		repo.expectVersion(t, "qry dev\n")
	})
	t.Run("プレリリースのタグ", func(t *testing.T) {
		repo.git(t, "tag", "v0.2.0-rc.1")
		repo.expectVersion(t, "qry dev\n")
	})
	t.Run("commit していない変更", func(t *testing.T) {
		repo.git(t, "tag", "v0.2.0")
		repo.expectVersion(t, "qry 0.2.0\n")
		if err := os.WriteFile(filepath.Join(repo.dir, "untracked"), nil, 0o644); err != nil {
			t.Fatal(err)
		}
		repo.expectVersion(t, "qry dev\n")
	})
}

// sourceRepo は、タグを自由に付けられるように qry のソースを写した git リポジトリ。
type sourceRepo struct {
	dir string
}

func newSourceRepo(t *testing.T) sourceRepo {
	t.Helper()
	repo := sourceRepo{dir: t.TempDir()}
	for _, name := range []string{"go.mod", "go.sum", "main.go"} {
		b, err := os.ReadFile(filepath.Join("..", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(repo.dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.CopyFS(filepath.Join(repo.dir, "internal"), os.DirFS(filepath.Join("..", "internal"))); err != nil {
		t.Fatal(err)
	}
	repo.git(t, "init", "--quiet")
	repo.git(t, "add", ".")
	repo.git(t, "commit", "--quiet", "-m", "first")
	return repo
}

// git は、開発者の設定（署名など）の影響を受けないようにして git を動かす。
func (r sourceRepo) git(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = r.dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=qry", "GIT_AUTHOR_EMAIL=qry@example.com",
		"GIT_COMMITTER_NAME=qry", "GIT_COMMITTER_EMAIL=qry@example.com",
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

// expectVersion は、今の状態のソースをビルドし、--version の結果を確かめる。
func (r sourceRepo) expectVersion(t *testing.T, want string) {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "qry")
	if err := buildQry(r.dir, binary); err != nil {
		t.Fatal(err)
	}
	got := startCmd(t, exec.Command(binary, "--version"), command{Args: []string{"--version"}}).wait()
	if got != (result{ExitCode: 0, Stdout: want}) {
		t.Errorf("qry --version = %+v, want stdout %q、終了コード 0", got, want)
	}
}
