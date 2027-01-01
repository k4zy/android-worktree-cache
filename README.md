# awtc · Android WorkTree Cache

Create a detached Git worktree beside an Android project and print a quoted
`cd` command. awtc never starts Gradle.

See the [agent guide](docs/agents.md) for scripted use, verification and cleanup.

## Install

Starting with **v0.1.1** (forthcoming), install on macOS or Linux
(amd64 or arm64) with Bash 3.2+, curl, tar, awk and either sha256sum or shasum.
The standalone binary needs modern Git. For CI, enable `set -o pipefail` in
the calling Bash shell so a failed installer download fails the step.

```sh
curl -qfsSL --proto '=https' https://github.com/k4zy/android-worktree-cache/releases/latest/download/install.sh | bash -s -- --version v0.1.1
```

The URL fetches the latest installer. The required version pins the binary.
To install the original release once the installer is published, use
`--version v0.1.0`. The installer checks the archive against that release's
SHA256SUMS. This detects corruption and relies on trust in the GitHub release.

To review the script first and pin both downloads, run these commands in
a fresh directory. Inspect the file before running the last command.

```sh
curl -qfsSL --proto '=https' -o install.sh https://github.com/k4zy/android-worktree-cache/releases/download/v0.1.1/install.sh
cat install.sh
bash install.sh --version v0.1.1
```

The installer writes to `$HOME/.local/bin` and leaves your shell configuration
alone. For the current shell, run `export PATH="$HOME/.local/bin:$PATH"`,
then `awtc --version`. It refuses any existing `awtc`, including manual
installs and symlinks. For upgrades or repeat installs, append
`--bin-dir "$HOME/.local/awtc-v0.1.1/bin"` to the installer arguments
and put that directory first on PATH. Choose a fresh absolute path in a
directory you control with no symlink components.

## Build from source

To build from a reviewed checkout
with Go 1.27.5 (standard library only), run the following. Local builds
report `dev`. The final two commands build and check all four archives in a
new directory and test the native installer offline using a Python 3 fixture.

```sh
export CGO_ENABLED=0 GOTOOLCHAIN=local
go test ./... && go vet ./...
go build -o awtc .
./awtc --help
bash scripts/release.sh v0.1.1 dist
python3 scripts/test-install.py dist v0.1.1
```

## Quickstart (unreleased)

From a clean, trusted project root with a tracked, executable regular
`gradlew` file, choose a new sibling name.

```sh
awtc --trust-source --dry-run . review
awtc --trust-source . review
```

The first command previews the checkout. The second creates `../review`
at the source commit with **detached HEAD**. Copy the printed `cd` command
into your shell to enter the worktree. To start a branch there, run
`git switch -c feature`.

Standard output contains only the quoted `cd` command. Progress and warnings
go to standard error. Use a single printable directory name without surrounding
whitespace. For a leading dash, use `awtc --trust-source -- . -review`.

### Compatibility with v0.1.1

The deprecated `--task TASK` and `--offline` flags retain the old two-line
output when explicitly supplied. The final line includes a Gradle command
with `--build-cache`. Using `--offline` alone selects `help`. awtc only
prints the command and never executes it.

## What gets reused?

Use the same Gradle user home in both worktrees for local cache reuse.
Gradle can restore cacheable task outputs when input keys match.
Check the build output for `FROM-CACHE`. Changed inputs, absolute paths
and non-cacheable tasks can limit reuse. Speedups aren't guaranteed.

awtc never copies or links mutable caches. Git checks out tracked files
and awtc rejects tracked `.gradle` paths.

### Optional example: warm the build cache

Run this command in the source project to populate the cache, then run
the same command in the new worktree. Substitute your project's equivalent
task in both places. awtc never runs Gradle.

```sh
./gradlew --build-cache :app:assembleDemoDebug
```

### Android SDK setup (unreleased)

After checkout, awtc creates a private (0600) root `local.properties`
only if the file is absent and Git confirms it is ignored and untracked.
The new file contains just one escaped, absolute `sdk.dir`. Dry runs skip
SDK setup entirely.

1. awtc tries the last `sdk.dir` in the source root's `local.properties`.
   Relative paths resolve from that root. The file must be a regular file
   with one link, at most 1 MiB. Use Java properties byte-stream syntax
   (Latin-1, backslash escapes, Unicode escapes and continued lines).
   Invalid Unicode escapes in keys or SDK values invalidate this source.
2. If that fails, awtc tries an absolute `ANDROID_HOME`. It does not
   consult `ANDROID_SDK_ROOT`, expand variables or search common locations.

Paths must be printable and point to existing directories without symlink
components. awtc does not verify installed packages. If neither location
works or the destination cannot safely be created, awtc warns on stderr
and still prints the shell command. Check any existing `local.properties`
or set `ANDROID_HOME` before building. Git still checks out tracked files
as usual.

## Trust and lifecycle

`--trust-source` means you trust the repository, Git configuration, filters,
wrapper, plugins and cache producers. Check remote cache and publishing
settings before building. Git hooks are disabled for awtc's Git commands.
Use a private parent directory and avoid concurrent edits. Git status must
be clean, including untracked files but excluding ignored files.

Unset all `GIT_*` overrides except `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_NOSYSTEM`,
`GIT_PAGER` and `GIT_TERMINAL_PROMPT`. Argument and guard failures exit
with status 2. Operational errors exit with status 1.

Existing destinations (including dangling symlinks) are refused. A failed checkout may leave a partial
directory or registration for inspection. There is no automatic cleanup.
Use `git worktree list` to inspect worktrees.

## Earlier benchmark

One host, serial runs, warm dependencies and daemon, same
[Now in Android revision](https://github.com/android/nowinandroid/commit/2982e63cb691ad49cd009aab43dc206fee6699c2).
For `:core:ui:compileDemoDebugKotlin` in fresh worktrees, median time was
**13.577 s** with the build cache disabled and **2.239 s** with a populated
cache. 25 of 31 tasks hit the cache. All 33 UI class file hashes matched
the seed build. These offline trials used fixed compiler and resource
settings that awtc leaves to your project.

Cross-revision reuse, Android Studio Sync and IDE indexing are unverified.
Android Studio index acceleration is a roadmap idea only.
