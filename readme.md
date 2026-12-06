# go-mod-upgrade

[![Build Status](https://github.com/oligot/go-mod-upgrade/actions/workflows/go.yaml/badge.svg)](https://github.com/oligot/go-mod-upgrade/actions/workflows/go.yaml)
[![License](https://img.shields.io/github/license/oligot/go-mod-upgrade)](/license)
[![Release](https://img.shields.io/github/v/release/oligot/go-mod-upgrade.svg)](https://github.com/oligot/go-mod-upgrade/releases/latest)

> Update outdated Go dependencies interactively 

![Screenshot](screenshot.png)

Major version updates are supported by default via the [pkg.go.dev API](https://pkg.go.dev/v1beta).

## Why

The Go wiki has a great section on [How to Upgrade and Downgrade Dependencies](https://go.dev/wiki/Modules#how-to-upgrade-and-downgrade-dependencies).
One can run the command
```bash
go list -u -f '{{if (and (not (or .Main .Indirect)) .Update)}}{{.Path}}: {{.Version}} -> {{.Update.Version}}{{end}}' -m all 2> /dev/null
```
to view available upgrades for direct dependencies.
Unfortunately, the output is not actionable, i.e. we can't easily use it to update multiple dependencies.

This tool is an attempt to make it easier to update multiple dependencies interactively.
This is similar to [yarn upgrade-interactive](https://legacy.yarnpkg.com/en/docs/cli/upgrade-interactive/), but for Go.

## Install

Pre-compiled binaries for Windows, OS X and Linux are available in the [releases page](https://github.com/oligot/go-mod-upgrade/releases).

Alternatively, with the Go toolchain, you can do

```
go install github.com/oligot/go-mod-upgrade@latest
```

## Usage

In a Go project which uses modules, you can now run
```
go-mod-upgrade
```

### List available upgrades

To see what upgrades are available without any interactivity, use the `--list` flag:
```
go-mod-upgrade --list
```

This will display all available module upgrades using the same color coding as the interactive mode, making it perfect for CI/CD pipelines or when you just want to check what's available.

Colors in module names help identify the update type:
* magenta for a major update
* yellow for a minor update
* green for a patch update
* red for a prerelease update

To print the upgrades as JSON (including held-back modules and discovery warnings), add `--json`:
```
go-mod-upgrade --list --json
```

Pass module paths as arguments to restrict listing, selection and `--force` to those modules (flags go before the paths):
```
go-mod-upgrade --force github.com/foo/bar github.com/foo/baz
```

### Cooldown

To avoid adopting a version the moment it is released, use the `--cooldown` flag
to require that a version has been published for a given period:

```
go-mod-upgrade --cooldown 7d
```

Accepted values, following [npm-check-updates](https://github.com/raineorshine/npm-check-updates#cooldown):

| Value | Meaning |
| --- | --- |
| `7` | 7 days |
| `7d` | 7 days |
| `12h` | 12 hours |
| `30m` | 30 minutes |

When the latest version falls inside the cooldown window, go-mod-upgrade offers
the greatest version that is old enough instead, annotating the row with the
version it withheld:

```
github.com/foo/bar  1.2.0 -> 1.3.0  (1.4.0 held, 2d old)
```

If no version satisfies the window, the module is held back entirely and
reported after discovery:

```
1 module held back by cooldown (7d):
  github.com/only/new 1.0.1 (1d old)
```

Note that Go reports the VCS tag time of a version, not a server-side publish
time as npm does, so someone in control of a repository could backdate a tag.
Treat cooldown as a way to let a release settle before adopting it, rather than
as a hard guarantee against a compromised release.

Additional options can be specified via the CLI global options:

```
GLOBAL OPTIONS:
   --pagesize int, -p int                                     Specify page size (default: 10)
   --force, -f                                                Update all modules (or the given ones) in non-interactive mode
   --list, -l                                                 List available module upgrades without interactivity
   --verbose, -v                                              Verbose mode
   --hook string                                              Hook to execute for each updated module
   --ignore string, -i string [ --ignore string, -i string ]  Ignore modules matching the given regular expression
   --no-major                                                 Disable checking for major version updates
   --no-cache                                                 Skip the disk cache when checking for major version updates
   --json                                                     With --list, print the upgrades as JSON
   --cooldown string, -c string                               Only consider versions published at least this long ago (e.g. 7, 7d, 12h, 30m)
   --help, -h                                                 show help
   --version                                                  print the version
```

Major version lookups are cached on disk for 24 hours in
`os.UserCacheDir()/go-mod-upgrade` (`~/Library/Caches/go-mod-upgrade` on macOS,
`$XDG_CACHE_HOME/go-mod-upgrade` or `~/.cache/go-mod-upgrade` on Linux). Set
`GOMODUPGRADE_CACHE_DIR` to use a different directory.

## Agent skill

The `go-mod-upgrade` skill lets a coding agent do the upgrade for you: it lists the available upgrades, applies the ones you pick,
builds and tests, and migrates or reverts breaking major versions one at a time. Changes are left staged for review.

Install it for Claude Code, Codex and Cursor with
```
npx skills add oligot/go-mod-upgrade
```
or, in Claude Code, with
```
/plugin marketplace add oligot/go-mod-upgrade
/plugin install go-mod-upgrade@go-mod-upgrade
```
or copy [`skills/go-mod-upgrade`](skills/go-mod-upgrade) into your agent's skills directory.

## Changelog

See [CHANGELOG.md](CHANGELOG.md).

## Integration

You may also use go-mod-upgrade with these tools:

* [Dev Container Feature](https://github.com/thediveo/devcontainer-features/blob/master/src/go-mod-upgrade/README.md)
