---
name: go-mod-upgrade
description: Upgrade outdated Go dependencies safely with go-mod-upgrade. Use when the user asks to upgrade or update Go dependencies, bump Go modules, or find outdated Go modules. Lists upgrades, applies the chosen ones, builds and tests, and migrates or reverts breaking major versions.
---

# Upgrade Go dependencies

Drives the `go-mod-upgrade` CLI. Always put flags BEFORE module paths
(`go-mod-upgrade --force --cooldown 7d github.com/a/b`). Never commit, push or stash.

## 1. Preflight

- `go-mod-upgrade --help` must mention `--json`. If the command is missing or doesn't,
  offer `go install github.com/oligot/go-mod-upgrade@latest` and wait for a yes.
- `git status --porcelain`. If dirty, explain that reverting a failed upgrade can
  destroy uncommitted work, and ask before continuing. If this is not a git repo, say
  that revert is unavailable and ask before continuing. Outside git there are no
  checkpoints: on any failure offer only "fix it" or "stop", and run no `git` commands.
- **Build and test** (used for the baseline and after every upgrade) means
  `go vet ./...` then `go test ./...`. Do not use `go build ./...`: with a single main
  package it writes a binary into the tree, and the next checkpoint would stage it.
  In single-module mode run them at the module root. In workspace mode
  (`go env GOWORK` non-empty and not `off`) run them in every module directory listed
  in `go.work`, not just those with upgrades: the workspace root may have no module,
  and a member can break through another.
- Baseline: build and test before touching anything. If it already fails, tell the
  user and ask whether to continue; judge every later run against this baseline, not
  against "all green".

## 2. List

Run `go-mod-upgrade --list --json` plus any flags the user asked for (`--cooldown 7d`,
`--no-major`, `--ignore <regexp>`). Output:
`{"modules":[{dir,name,from,to,type,prerelease,unstable,...}],"held":[...],"warnings":[...]}`.

Show modules grouped by `type` (major / minor / patch). Flag `unstable` (v0 module, may
break) and `prerelease`. Show `held` (held back by cooldown) and every `warning` (for
example, "major check didn't run" means "no majors" is unknown). In workspace mode a
module appears once per `dir`: merge entries with the same `name` and show it once.

## 3. Pick

The user chooses in their own words. Repeat the final list back and get a go-ahead
before changing anything. Never upgrade a module that was not picked.

Names passed to the CLI are exact matches on `name` (the new `/vN` path for a major). An
unknown or held-back name makes the command exit 1 before changing anything.

**Pass the same `--cooldown` / `--ignore` / `--no-major` flags to every `--force` run as
to `--list`**, otherwise targets are recomputed without them.

## Checkpoint and revert (git only; outside git skip every checkpoint and revert step)

- Checkpoint: `git add -A :/` (staging, not committing).
- Revert: `git restore :/ && git clean -fd :/`. Repo-root pathspecs, so it works from
  any subdirectory and undoes everything since the last checkpoint.

## 4. Batch: minor and patch

All picked modules with `type` minor/patch and `unstable: false`, in one run:

1. Checkpoint.
2. `go-mod-upgrade --force [flags] <name> <name> …`
3. Build and test.

On failure, show the output and offer: fix it, or revert the whole batch. If the fix
attempt doesn't get back to the baseline, offer the revert. Majors start only from a
state that builds and tests as well as the baseline. After success, checkpoint.

## 5. One at a time: majors and unstable

Each picked `major`, and each picked `unstable: true` upgrade, separately:

1. Checkpoint.
2. `go-mod-upgrade --force [flags] <name>`
3. Build and test.
4. On failure, show the failing output and offer:
   - **Migrate**: change the user's code to the new API, rebuild, retest. If it still
     fails after a reasonable attempt, offer the revert.
   - **Revert**: restore the checkpoint and move on.
5. After success (or successful migration), checkpoint.

Upgrading one module can pull others up (Go picks the highest required version, so
earlier steps often raise `golang.org/x/*`). If a `--force` exits with "no upgrade
available" for a picked module, an earlier step already pulled it in: note it and move
on. That is not a failure, so no migrate or revert.

## 6. Summary

Report:

- upgraded (from → to)
- migrated, and which files the migration touched
- reverted, and why
- any change to the `go` or `toolchain` lines of `go.mod`
- `require` lines in `go.mod` that changed but were not picked (transitive bumps)
- held back (cooldown) or not picked

Changes are left staged and uncommitted; the user reviews with `git diff --cached`.
