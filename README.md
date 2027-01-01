# awtc · Android WorkTree Cache

Create a detached Git worktree beside an Android project and print a Gradle
command you can review. This proof of concept never starts Gradle.

## Install

When [v0.1.0](https://github.com/k4zy/android-worktree-cache/releases/tag/v0.1.0)
is released, use the standalone binary for macOS or Linux on amd64 or arm64.
You need modern Git and a POSIX shell. Run this in a fresh directory with
curl, tar and shasum. It verifies the archive against the release checksum
and installs for your account only.

```sh
(
  set -eu
  case "$(uname -s)" in
    Darwin) os=darwin ;;
    Linux) os=linux ;;
    *) exit 1 ;;
  esac
  case "$(uname -m)" in
    x86_64) arch=amd64 ;;
    arm64|aarch64) arch=arm64 ;;
    *) exit 1 ;;
  esac
  base=https://github.com/k4zy/android-worktree-cache/releases/download/v0.1.0
  file=awtc_${os}_${arch}.tar.gz
  curl -fsSLO "$base/$file"
  curl -fsSLO "$base/SHA256SUMS"
  awk -v f="$file" '$2 == f {print $1 "  " f}' SHA256SUMS | shasum -a 256 -c -
  tar -xzf "$file" awtc
  mkdir -p "$HOME/.local/bin"
  install -m 755 awtc "$HOME/.local/bin/awtc"
  "$HOME/.local/bin/awtc" --version
)
```

Include `$HOME/.local/bin` on your PATH. To build from a reviewed checkout
with Go 1.27.5 (standard library only), run the following. Local builds
report `dev`. The final command builds and verifies all four archives in a
new directory without publishing.

```sh
export CGO_ENABLED=0 GOTOOLCHAIN=local
go test ./... && go vet ./...
go build -o awtc .
./awtc --help
bash scripts/release.sh v0.1.0 dist
```

## Try it

Start at a clean, trusted project root. Git must track `gradlew` there as
an executable regular file. Symlinks are rejected. Choose a new sibling
name and a task your project supports. Use a single printable directory
name without surrounding whitespace. For leading dashes, put options first,
as in `awtc --trust-source --dry-run --task=help -- . -review`.

For cache hits on the first worktree build, Gradle's build cache must
already contain compatible outputs. To populate it, run
`./gradlew --build-cache :app:assembleDebug` in the original project first.

```sh
awtc . review --trust-source --dry-run --task :app:assembleDebug
awtc . review --trust-source --task :app:assembleDebug
```

The first command previews the plan. The second starts `review` at the
source commit with **detached HEAD**. To start developing immediately,
create a branch in the new worktree from the original project root.

```sh
git -C ../review switch -c feature
```

Review the last line printed by awtc before running it in your shell. It changes into the
new worktree and runs `./gradlew --build-cache :app:assembleDebug`.
The task defaults to `help`. Add `--offline` only if the wrapper distribution
and dependencies are ready. Offline mode does not sandbox scripts.

## What gets reused?

Use the same Gradle user home in both worktrees for local cache reuse.
Gradle can restore cacheable task outputs when input keys match.
Check the build output for `FROM-CACHE`. Changed inputs, absolute paths
and non-cacheable tasks can limit reuse. Speedups aren't guaranteed.

awtc never copies or links mutable caches. Git checks out tracked files
and awtc rejects tracked `.gradle` paths. Ignored files such as
`local.properties` stay behind. Configure SDK access separately if needed.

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
