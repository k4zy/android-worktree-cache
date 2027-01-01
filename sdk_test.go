package main

import (
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

func TestSDKCLI(t *testing.T) {
	for _, scenario := range []string{"normal", "escaped", "relative", "fallback", "missing", "invalid", "malformed", "symlink", "hardlink", "fifo", "tracked", "unignored", "dry"} {
		t.Run(scenario, func(t *testing.T) {
			f := setup(t)
			src := f.src + "/local.properties"
			dst := f.root + "/new/local.properties"
			sdk := f.root + "/sdk"
			check(t, os.Mkdir(sdk, 0700))
			if scenario != "unignored" {
				check(t, os.WriteFile(f.src+"/.gitignore", []byte(".gradle/\nbuild/\nlocal.properties\n"), 0644))
				f.commit()
			}
			input := "token=private-marker\nsdk.dir=" + sdk + "\npassword=private-marker\n"
			want := ""
			args := []string{"--trust-source", f.src, "new"}
			switch scenario {
			case "normal":
				f.env = append(f.env, "ANDROID_HOME="+f.root)
				want = "sdk.dir=" + sdk + "\n"
			case "escaped":
				suffix := "/a\\ b\\:\\=\\\\\\u65e5"
				check(t, os.Mkdir(sdk+"/a b:=\\日", 0700))
				input = " ! sdk.dir=wrong\r\nsdk.dir=wrong\r\n sdk\\u002edir : " + sdk + "\\\r\n  " + suffix + "\r\nother=private-marker\n"
				want = "sdk.dir=" + sdk + suffix + "\n"
			case "relative":
				input = "sdk.dir ../sdk\n"
				want = "sdk.dir=" + sdk + "\n"
			case "fallback", "unignored":
				f.env = append(f.env, "ANDROID_HOME="+sdk)
				input = ""
				if scenario == "fallback" {
					want = "sdk.dir=" + sdk + "\n"
				}
			case "missing":
				input = ""
			case "invalid":
				input = "sdk.dir=" + sdk + "/private-marker\n"
			case "malformed":
				input += "sdk.dir=\\uZZZZprivate-marker\n"
			case "symlink", "hardlink":
				check(t, os.WriteFile(sdk+"/config", []byte(input), 0600))
				link := os.Link
				if scenario == "symlink" {
					link = os.Symlink
				}
				check(t, link(sdk+"/config", src))
				input = ""
			case "fifo":
				check(t, syscall.Mkfifo(src, 0600))
				input = ""
			case "dry":
				args = append(args, "--dry-run")
			}
			if input != "" {
				check(t, os.WriteFile(src, []byte(input), 0600))
			}
			if scenario == "tracked" {
				f.git("add", "-f", "local.properties")
				f.commit()
			}
			exe, err := os.Executable()
			check(t, err)
			cmd := exec.Command(exe, args...)
			cmd.Env = f.env
			out, err := cmd.CombinedOutput()
			check(t, err)
			log := string(out)
			if strings.Contains(log, "private-marker") || strings.Contains(log, sdk) {
				t.Fatal("leaked SDK or other properties")
			}
			if scenario == "dry" {
				absent(t, f.root+"/new")
				return
			}
			if !strings.Contains(log, "cd "+quote(f.root+"/new")) || strings.Contains(log, "ANDROID_HOME") != (want == "") {
				t.Fatalf("unexpected CLI output %s", log)
			}
			if input != "" && read(t, src) != input {
				t.Fatal("changed source")
			}
			if scenario == "tracked" {
				if read(t, dst) != input {
					t.Fatal("changed tracked file")
				}
			} else if want == "" {
				absent(t, dst)
			} else {
				if read(t, dst) != want {
					t.Fatal("wrong generated properties")
				}
				info, err := os.Lstat(dst)
				check(t, err)
				if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
					t.Fatal("unsafe output")
				}
			}
			if f.git("-C", f.root+"/new", "status", "--porcelain") != "" {
				t.Fatal("dirty worktree")
			}
		})
	}
}

func TestExistingSDKFile(t *testing.T) {
	f := setup(t)
	t.Setenv("ANDROID_HOME", f.root)
	check(t, os.WriteFile(f.src+"/.gitignore", []byte("local.properties\n"), 0644))
	path := f.src + "/local.properties"
	check(t, os.WriteFile(path, []byte("original"), 0600))
	if setupSDK(f.root, f.src) || read(t, path) != "original" {
		t.Fatal("overwrote existing file")
	}
	check(t, os.Symlink("missing", f.src+"/alternate"))
	check(t, os.Rename(f.src+"/alternate", path))
	if setupSDK(f.root, f.src) {
		t.Fatal("accepted dangling symlink")
	}
	absent(t, f.src+"/missing")
}
