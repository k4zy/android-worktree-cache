// awtc creates a detached sibling and prints a shell-quoted cd command.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

var version = "dev"

const usage = `Usage: awtc --trust-source [--dry-run] [--] SOURCE NAME

Create a detached sibling of a clean Git repository and print a cd command.
  --trust-source  Trust the repository, Git configuration and build scripts
  --dry-run       Only show the plan
  --version       Print version
  -h, --help      Show help

Agent guide: https://github.com/k4zy/android-worktree-cache/blob/main/docs/agents.md`

type guard string

func (g guard) Error() string { return string(g) }

type options struct {
	source, name, task  string
	trust, dry, offline bool
}

var taskPattern = regexp.MustCompile(`^:?[\pL\pN_.][\pL\pN_.-]*(?::[\pL\pN_.][\pL\pN_.-]*)*$`)

// Accept options on either side of the positional arguments.
func parse(args []string) (options, error) {
	o := options{}
	var pos []string
	for len(args) > 0 {
		a := args[0]
		args = args[1:]
		switch a {
		case "-h", "--help":
			fmt.Println(usage)
			return options{}, nil
		case "--version":
			fmt.Println(version)
			return options{}, nil
		case "--trust-source":
			o.trust = true
		case "--dry-run":
			o.dry = true
		case "--offline":
			o.offline = true
		case "--":
			pos = append(pos, args...)
			args = nil
		case "--task":
			if o.task != "" {
				return o, guard("expected only one task")
			}
			if len(args) == 0 || args[0] == "" {
				return o, guard("missing task")
			}
			o.task, args = args[0], args[1:]
		default:
			if value, ok := strings.CutPrefix(a, "--task="); ok {
				if o.task != "" || value == "" {
					return o, guard("expected one nonempty task")
				}
				o.task = value
			} else if strings.HasPrefix(a, "-") && a != "-" {
				return o, guard(fmt.Sprintf("unknown option %q", a))
			} else {
				pos = append(pos, a)
			}
		}
	}
	if len(pos) != 2 || !o.trust {
		return o, guard("expected --trust-source SOURCE NAME (see --help)")
	}
	if o.offline && o.task == "" {
		o.task = "help"
	}
	if o.task != "" && !taskPattern.MatchString(o.task) {
		return o, guard("expected a single Gradle task such as :app:assembleDebug")
	}
	o.source, o.name = pos[0], pos[1]
	return o, nil
}

func printable(s string) bool {
	return utf8.ValidString(s) && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}

func quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}

func run(o options) error {
	for _, v := range os.Environ() {
		k, _, _ := strings.Cut(v, "=")
		switch k {
		case "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM", "GIT_PAGER", "GIT_TERMINAL_PROMPT":
			continue
		}
		if strings.HasPrefix(k, "GIT_") {
			return guard("unset Git overrides first")
		}
	}
	if o.source == "" || o.name == "" || o.name == "." || o.name == ".." ||
		strings.Contains(o.name, "/") || strings.TrimSpace(o.name) != o.name || !printable(o.name) {
		return guard("use a real source and a single sibling name")
	}
	raw := o.source
	if !filepath.IsAbs(raw) {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		raw = cwd + "/" + raw
	}
	for strings.HasSuffix(raw, "/") || strings.HasSuffix(raw, "/.") {
		raw = strings.TrimSuffix(strings.TrimSuffix(raw, "/."), "/")
	}
	if raw == "" {
		return guard("expected a repository with a sibling directory")
	}
	info, err := os.Lstat(raw)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return guard("expected a real source directory")
	}
	src, err := filepath.EvalSymlinks(raw)
	if err != nil {
		return err
	}
	dst := filepath.Join(filepath.Dir(src), o.name)
	if !printable(dst) || src == "/" {
		return guard("invalid destination path")
	}
	if _, err = os.Lstat(dst); err == nil {
		return guard("destination already exists")
	} else if !os.IsNotExist(err) {
		return err
	}

	git := func(args ...string) (string, error) {
		cmd := exec.Command("git", append([]string{"--no-optional-locks", "-c", "core.hooksPath=/dev/null", "-C", src}, args...)...)
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		return string(out), err
	}
	top, err := git("rev-parse", "--show-toplevel")
	if err != nil {
		return err
	}
	// Git and the filesystem may use different Unicode normalization.
	root, err := os.Stat(strings.TrimSuffix(top, "\n"))
	if err != nil {
		return err
	}
	if !os.SameFile(info, root) {
		return guard("expected repository root")
	}
	head, err := git("rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return err
	}
	rev := strings.TrimSuffix(head, "\n")
	status, err := git("status", "--porcelain", "--untracked-files=normal", "--ignore-submodules=none")
	if err != nil {
		return err
	}
	if status != "" {
		return guard("dirty source")
	}
	// Include tree entries so even an empty tracked .gradle directory is refused.
	tree, err := git("ls-tree", "-rtz", rev)
	if err != nil {
		return err
	}
	tracked := false
	for entry := range strings.SplitSeq(tree, "\x00") {
		meta, path, _ := strings.Cut(entry, "\t")
		if strings.EqualFold(filepath.Base(path), ".gradle") {
			return guard("refusing tracked .gradle paths")
		}
		if path == "gradlew" && strings.HasPrefix(meta, "100755 blob ") {
			tracked = true
		}
	}
	wrapper := filepath.Join(src, "gradlew")
	info, err = os.Lstat(wrapper)
	const execute = 1
	if !tracked || err != nil || !info.Mode().IsRegular() || syscall.Access(wrapper, execute) != nil {
		return guard("expected a tracked executable regular file named gradlew at the project root")
	}
	// Preserve the two-line stdout format for legacy invocations.
	progress := os.Stderr
	if o.task != "" {
		progress = os.Stdout
	}
	if o.dry {
		fmt.Fprintf(progress, "Plan %q %s\n", dst, rev)
	} else {
		fmt.Fprintf(progress, "Creating %q %s\n", dst, rev)
		if err = os.Mkdir(dst, 0700); err != nil {
			return err
		}
		if _, err = git("worktree", "add", "--detach", dst, rev); err != nil {
			return err
		}
		if !setupSDK(src, dst) {
			fmt.Fprintln(os.Stderr, "awtc: SDK setup skipped; check local.properties or set ANDROID_HOME")
		}
	}
	if o.task == "" {
		fmt.Println("cd", quote(dst))
		return nil
	}
	flags := "--build-cache"
	if o.offline {
		flags += " --offline"
	}
	fmt.Printf("cd %s && ./gradlew %s %s\n", quote(dst), flags, o.task)
	return nil
}

func main() {
	o, err := parse(os.Args[1:])
	if err == nil && o.trust {
		err = run(o)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "awtc:", err)
		var g guard
		if errors.As(err, &g) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}
