package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMain(m *testing.M) {
	if os.Getenv("AWTC_TEST_CLI") == "1" {
		main()
		return
	}
	os.Exit(m.Run())
}

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func absent(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatalf("expected absent %q: %v", path, err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, e := os.ReadFile(path)
	check(t, e)
	return string(b)
}

type fixture struct {
	*testing.T
	root, src string
	env       []string
}

func (f *fixture) command(code int, dir, program string, args ...string) string {
	f.Helper()
	cmd := exec.Command(program, args...)
	cmd.Dir, cmd.Env = dir, f.env
	out, err := cmd.Output()
	if err != nil && cmd.ProcessState == nil {
		f.Fatal(err)
	}
	if cmd.ProcessState.ExitCode() != code {
		var stderr []byte
		if e, ok := err.(*exec.ExitError); ok {
			stderr = e.Stderr
		}
		f.Fatalf("%s %q: want %d, got %v %s %s", program, args, code, err, out, stderr)
	}
	return string(out)
}

func (f *fixture) git(args ...string) string { f.Helper(); return f.command(0, f.src, "git", args...) }

func (f *fixture) commit() {
	f.git("add", ".")
	f.git("-c", "user.name=test", "-c", "user.email=test@example.invalid", "commit", "-qm", "fixture")
}

func (f *fixture) cli(code int, args ...string) string {
	f.Helper()
	exe, err := os.Executable()
	check(f.T, err)
	return f.command(code, f.root, exe, args...)
}

func (f *fixture) reject() {
	f.Helper()
	if f.git("status", "--porcelain") != "" {
		f.Fatal("fixture dirty")
	}
	f.cli(2, f.src, "new", "--trust-source")
	f.cli(2, f.src, "new", "--trust-source", "--dry-run")
	absent(f.T, f.root+"/new")
}

func setup(t *testing.T) *fixture {
	root, err := filepath.EvalSymlinks(t.TempDir())
	check(t, err)
	f := &fixture{t, root, root + "/-source's 日本", []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + root,
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_PAGER=cat", "GIT_TERMINAL_PROMPT=0",
		"GRADLE_USER_HOME=" + root + "/home", "AWTC_TEST_CLI=1",
	}}
	check(t, os.Mkdir(f.src, 0700))
	f.git("init", "-q")
	check(t, os.WriteFile(f.src+"/gradlew", []byte("#!/bin/sh\nprintf '%s\\n' \"$PWD\" \"$@\" > \"$HOME/called\"\n"), 0755))
	check(t, os.WriteFile(f.src+"/.gitignore", []byte(".gradle/\nbuild/\n"), 0644))
	f.commit()
	for _, name := range []string{".gradle", "build"} {
		dir := f.src + "/" + name
		check(t, os.Mkdir(dir, 0700))
		check(t, os.WriteFile(dir+"/cache.lock", []byte("untouched"), 0600))
		t.Cleanup(func() {
			if read(t, dir+"/cache.lock") != "untouched" {
				t.Error("cache changed")
			}
		})
	}
	return f
}

func TestGuards(t *testing.T) {
	f := setup(t)
	f.cli(2, f.src, "new")
	f.cli(2, f.src, "new", "--trust")
	for _, args := range [][]string{{"--task"}, {"--task="}, {"--task=a", "--task", "b"}, {"--task=--scan"}, {"--task", "help --scan"}, {"--task", ":app::test"}, {"--task=:app:-test"}, {"--task=a;id"}, {"--off"}, {"--offline=false"}, {"--unknown"}, {"extra"}} {
		f.cli(2, append([]string{f.src, "new", "--trust-source"}, args...)...)
	}
	check(t, os.Symlink("missing", f.root+"/broken"))
	check(t, os.Symlink(f.src, f.root+"/alias"))
	for _, name := range []string{"", ".", "..", "../outside", "a/b", "broken", filepath.Base(f.src), " ", " x", "x ", "a\nb", "a\u202eb", "\xff"} {
		f.cli(2, f.src, name, "--trust-source")
	}
	for _, src := range []string{"alias", "alias/.", f.src + "/build"} {
		f.cli(2, src, "new", "--trust-source")
	}
	f.cli(1, "missing", "new", "--trust-source")
	f.env = append(f.env, "GIT_DIR="+f.src+"/.git")
	f.cli(2, f.src, "new", "--trust-source")
	f.env = f.env[:len(f.env)-1]
	check(t, os.WriteFile(f.src+"/extra", nil, 0600))
	f.cli(2, f.src, "new", "--trust-source")
	f.commit()
	check(t, os.WriteFile(f.src+"/gradlew", []byte("dirty"), 0755))
	f.cli(2, f.src, "new", "--trust-source", "--dry-run")
	f.cli(2, f.src, "new", "--trust-source")
	absent(t, f.root+"/new")
}

func TestWrapper(t *testing.T) {
	f := setup(t)
	w := f.src + "/gradlew"
	check(t, os.Rename(w, f.src+"/script"))
	f.commit()
	f.reject()
	check(t, os.Symlink("script", w))
	f.commit()
	f.reject()
	check(t, os.Remove(w))
	check(t, os.WriteFile(w, []byte("#!/bin/sh\n"), 0644))
	f.commit()
	f.reject()
	f.git("config", "core.filemode", "false")
	check(t, os.Chmod(w, 0755))
	f.reject()
	f.git("update-index", "--chmod=+x", "gradlew")
	f.commit()
	check(t, os.Chmod(w, 0644))
	f.reject()
}

func TestTrackedCache(t *testing.T) {
	f := setup(t)
	check(t, os.Mkdir(f.src+"/module", 0700))
	link := f.src + "/module/.gradle"
	check(t, os.Symlink("../.gradle", link))
	f.commit()
	f.reject()
	check(t, os.Remove(link))
	dir := f.src + "/module/.GrAdLe"
	check(t, os.Mkdir(dir, 0700))
	check(t, os.WriteFile(dir+"/file", nil, 0600))
	f.git("add", "-f", "module")
	f.commit()
	f.reject()
}

func TestWorktree(t *testing.T) {
	f := setup(t)
	help := f.cli(0, "--help")
	if f.cli(0, "--version") != "dev\n" || !strings.Contains(help, "--trust-source") ||
		!strings.Contains(help, "https://github.com/k4zy/android-worktree-cache/blob/main/docs/agents.md") ||
		strings.Contains(help, "--task") || strings.Contains(help, "--offline") {
		t.Fatal("help/version")
	}
	name := "team's 日本 $(touch injected)"
	dst := f.root + "/" + name
	check(t, os.WriteFile(f.src+"/.git/hooks/post-checkout", []byte("#!/bin/sh\ntouch \"$HOME/hook\"\n"), 0755))
	before := f.git("worktree", "list", "--porcelain")
	plan := f.cli(0, f.src, name, "--trust-source", "--dry-run")
	if plan != "cd "+quote(dst)+"\n" || before != f.git("worktree", "list", "--porcelain") {
		t.Fatal(plan)
	}
	absent(t, dst)
	out := f.cli(0, f.src, name, "--trust-source")
	if out != plan || f.command(0, f.root, "sh", "-c", out+"pwd") != dst+"\n" {
		t.Fatal(out)
	}
	if f.git("-C", dst, "rev-parse", "HEAD") != f.git("rev-parse", "HEAD") || f.git("-C", dst, "branch", "--show-current") != "" {
		t.Fatal("wrong HEAD")
	}
	for _, p := range []string{dst + "/.gradle", dst + "/build", f.root + "/called", f.root + "/hook"} {
		absent(t, p)
	}
	absent(t, f.root+"/injected")
	f.cli(2, f.src, name, "--trust-source")
	f.git("-C", dst, "switch", "-q", "-c", "feature")
	if f.git("-C", dst, "branch", "--show-current") != "feature\n" {
		t.Fatal("branch")
	}
}

func TestLegacyFlags(t *testing.T) {
	f := setup(t)
	dst := f.root + "/review"
	task := ":app:assembleDebug"
	out := f.cli(0, f.src, "review", "--trust-source", "--task", task, "--offline")
	absent(t, f.root+"/called")
	_, line, _ := strings.Cut(out, "\n")
	f.command(0, f.root, "sh", "-c", line)
	if read(t, f.root+"/called") != dst+"\n--build-cache\n--offline\n"+task+"\n" {
		t.Fatal(out)
	}
	out = f.cli(0, "--trust-source", "--offline", f.src, "offline")
	if !strings.HasSuffix(out, "&& ./gradlew --build-cache --offline help\n") {
		t.Fatal(out)
	}
	out = f.cli(0, "--trust-source", "--task=:app:test", "--", filepath.Base(f.src), "-review")
	if !strings.HasSuffix(out, "&& ./gradlew --build-cache :app:test\n") {
		t.Fatal(out)
	}
}

// Git refuses to reuse a missing registered worktree. Leave the new
// directory and the registration alone for the user to inspect.
func TestFailedCheckout(t *testing.T) {
	f := setup(t)
	dst := f.root + "/review"
	f.git("worktree", "add", "--detach", dst, "HEAD")
	check(t, os.Rename(dst, dst+"-saved"))
	before := f.git("worktree", "list", "--porcelain")
	if out := f.cli(1, f.src, "review", "--trust-source"); out != "" {
		t.Fatal(out)
	}
	if before != f.git("worktree", "list", "--porcelain") {
		t.Fatal("registration changed")
	}
	_, err := os.Stat(dst)
	check(t, err)
}
