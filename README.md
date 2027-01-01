# awtc · Android WorkTree Cache

Create a detached Git worktree beside an Android project and print a Gradle
command you can review. This proof of concept never starts Gradle.

## Try it

Use Python 3.8+ (standard library), modern Git and a POSIX shell on macOS
or Linux. Once the branch is available, clone it and review the executable.

```sh
git clone --branch feat/initial-awtc https://github.com/k4zy/android-worktree-cache.git
cd android-worktree-cache
less awtc
python3 test.py -v
```

If `$HOME/.local/bin` already exists on your PATH, link the reviewed file
there. Keep the clone in place or copy the executable instead.

```sh
ln -s "$PWD/awtc" "$HOME/.local/bin/awtc"
awtc --help
```

From a clean, trusted project root with an executable Gradle wrapper,
choose a new sibling name and a task your project supports.

```sh
awtc . review --trust-source --dry-run --task :app:assembleDebug
awtc . review --trust-source --task :app:assembleDebug
```

The first command previews the plan. The second checks out the same HEAD.
Review the last line before running it in your shell. It changes into the
new worktree and runs `./gradlew --build-cache :app:assembleDebug`.
The task defaults to `help`. Add `--offline` only if the wrapper distribution
and dependencies are ready. Offline mode does not sandbox scripts.

## What gets reused?

Run the same task with `--build-cache` in the original project first to
populate Gradle's local build cache. Use the same Gradle user home in both
worktrees. Gradle can restore cacheable task outputs when input keys match.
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

Existing destinations are refused. A failed checkout may leave a partial
directory or registration for inspection. There is no automatic cleanup.
Use `git worktree list` to inspect worktrees and `git switch -c my-feature`
in the new one to keep developing on a branch.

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
