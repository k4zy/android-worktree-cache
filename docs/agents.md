# Using awtc from an agent

Start in a known, clean Git project root with a tracked executable
`gradlew`. Use `--trust-source` only for a specific repository whose Git
configuration, filters and build scripts you trust. Never grant blanket
trust. Choose an unused sibling name in a private parent directory.

## Create and verify

```sh
awtc --trust-source . review
```

To preview first, run `awtc --trust-source --dry-run . review`. It checks
the source and prints the plan without creating a directory, registering
a worktree or writing SDK settings.

- **Exit 0** means success, including a preview or a skipped SDK setup.
- **Exit 2** means invalid arguments or a failed safety check.
- **Exit 1** means an operational error. Inspect for a partial checkout
  or registration before retrying.

By default stdout contains one quoted `cd` command. Progress and warnings
go to stderr. Never blindly evaluate shell output. Use the known paths
from the original project root after successful creation.

```sh
git -C "." worktree list --porcelain
git -C "../review" status --porcelain
```

Confirm the sibling is registered at the source commit with detached HEAD
and status output is empty. If the task needs a branch, use the intended
branch name, for example `git -C "../review" switch -c "feature"`.

## SDK and builds

awtc writes only `sdk.dir` to a new ignored, untracked `local.properties`.
It tries the source SDK directory first, then an absolute `ANDROID_HOME`.
If setup is skipped, check the warning and SDK configuration before building.
Never print secrets or dump properties files or the environment.

awtc never runs Gradle. Only when the task requires a build and the user
authorizes both runs, warm the cache in the source and repeat the same
task in the sibling using the same Gradle user home. For example, run
`./gradlew --build-cache :app:assembleDemoDebug` in each project root.

## Cleanup

Remove a worktree only with explicit authorization. Recheck its registration
and clean status, including any ignored files worth keeping. Preserve commits
before removal. Never force removal, delete a dirty worktree or delete a
branch as part of cleanup.
