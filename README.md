# cot lite

See how you and your coding agent work together, and what to change. A lightweight, standalone version of [cot](https://github.com/cot-intelligence/cot): one binary, with no collector, background process or account.

`cot-lite` reads the sessions Claude Code has saved on your machine, shows what is worth changing in how you work and how the agent works, and fixes it with one key. It never changes a session.

1. **Local checks** count what can be counted, in about a second.
2. **Your own Claude Code investigates**, if you agree. One agent per area searches your sessions and setup files, then a last one compares what they found.
3. **`cot` checks their work.** A finding needs quotes that really exist, and a fix that `cot` can make safely.
4. **It remembers**, so a later run can show whether something got better.

## Install

With [Homebrew](https://brew.sh), on macOS and Linux:

```bash
brew install cot-intelligence/tap/cot-lite
```

With the install script, on macOS and Linux:

```bash
curl -fsSL https://raw.githubusercontent.com/cot-intelligence/cli/main/install.sh | sh
```

It downloads the latest release, checks it against the published checksums, and puts `cot-lite` in `~/.local/bin`. It needs no `sudo` and changes no other file. Set `COT_LITE_DIR` for another folder, or `COT_LITE_VERSION` for another version:

```bash
curl -fsSL https://raw.githubusercontent.com/cot-intelligence/cli/main/install.sh | COT_LITE_DIR=/usr/local/bin COT_LITE_VERSION=0.1.0 sh
```

With [Go](https://go.dev/dl/) 1.21 or newer, on any system:

```bash
go install github.com/cot-intelligence/cli/cmd/cot-lite@latest
```

It ends up in `$(go env GOPATH)/bin`, which must be on your `PATH`.

For Windows without Go, download the zip file from [Releases](https://github.com/cot-intelligence/cli/releases).

| Installed with | Update | Remove |
|---|---|---|
| Homebrew | `brew upgrade cot-lite` | `brew uninstall cot-lite` |
| Install script | Run it again | `rm ~/.local/bin/cot-lite` |
| Go | Run it again | `rm "$(go env GOPATH)/bin/cot-lite"` |

Undo any fix you no longer want before you remove `cot-lite`, because fixes stay. What it remembers is in the `cot-lite` folder of your user configuration folder.

To let Claude look for more, you also need [Claude Code](https://claude.com/claude-code). Without it you get the local checks.

## What leaves your machine

Local checks send nothing. When agents investigate, the parts they read go to the AI provider your Claude Code uses, and count against your plan or API bill. `cot` asks before the first time and hides values that look like secrets, but it cannot recognize every secret. Use `--no-ai` to keep everything local.

The agents can only read, through `cot`'s own tools. They get no shell, files or network. What `cot` remembers, including quotes from sessions, is in `cot-lite/memory.json` in your user configuration folder, readable only by you.

## Usage

```bash
cot-lite
```

`cot-lite` shows what to fix. For the one you select, you see what happens, what the fix changes, and the exact text it adds to which file. **Press Enter to fix it.**

| Key | Does |
|---|---|
| `enter` | Fix it |
| `u` | Undo. The file goes back to how it was, also days later |
| `x` | Not useful: do not show it again |
| `w` | Show everything, with where it was seen |
| `q` | Quit |

A fix is a rule in `CLAUDE.md`, a slash command, a skill, a permission rule that blocks something or asks first, or hiding skills you never use. `cot` only adds. It never loosens a permission, never adds a hook, and leaves a file alone if it does not understand it. Community tools are the exception: Enter opens their page, and you decide.

Inside a git project, `cot` looks at that project. Anywhere else it looks at everything.

The command of the full [cot](https://github.com/cot-intelligence/cot) app is `cot`, so you can have both.

Outside a terminal, `cot-lite` prints a short list, `cot-lite show <name>` prints one finding, and `cot-lite dismiss <name>` hides one.

| Flag | Does |
|---|---|
| `--since 7d` | How far back to look, in days or weeks. The default is `30d` |
| `--global` | Look at every project |
| `--project <dir>` | Look at the project in that directory |
| `--json` | Print JSON |
| `--no-ai` | Do not start agents. Saved results are still shown |
| `--ai` | Let agents investigate without asking, also from a script |
| `--fresh` | Investigate everything again, not only after 20 new messages |
| `--budget 1` | Spending limit for each agent, in dollars at API prices |
| `--model sonnet` | Claude model that investigates |

## What it looks for

Agents investigate eight areas: your patterns, the agent's behavior, instructions, workflows, skills and tools, cost, security, and anything else that stands out. These local checks give them leads:

| Name | Habit |
|---|---|
| `secret-read` | The agent opens files that usually hold secrets |
| `risky-command` | The agent runs commands that can destroy work or run unknown code |
| `repeated-failure` | The agent repeats a failing step without changing anything |
| `unchecked-edits` | The agent changes code and stops without checking it |
| `long-output` | The agent reads very long command output |
| `go-aheads` | You keep telling the agent to go on |
| `repeated-request` | You type the same request in several sessions |
| `overlong-session` | You stay in one session until it no longer fits |
| `unused-skills` | You have skills installed that are never used. Only with every project in view |

Security habits are reported the first time. The others need at least three sessions, except `unused-skills`, which needs a history of ten. `unchecked-edits` must also happen in at least one in five turns that change code.

These are patterns, not proof. Press `w` to see the places, so you can judge. When a case is unclear, `cot` stays quiet rather than raise a false alarm, so it can miss some. Token counts are estimates. Values that look like secrets are hidden in the output, but check it before you share it.

## Development

You need Go 1.21 or newer, which fetches the version in `go.mod` by itself, and [Just](https://just.systems). The linter and release tool run through `go run` at pinned versions, so there is nothing else to install.

```bash
just build          # bin/cot-lite
just run --global   # run from source
just check          # everything CI runs
just snapshot       # release archives in dist/, not published
```

## Layout

```
cmd/cot-lite/         entry point: signals and exit code only
internal/cli/         commands: flags in, output out
internal/browse/      the screen: one look, one key
internal/change/      makes a fix in the person's setup, and undoes it
internal/analysis/    what cot does, from reading to report
internal/area/        what to look for, one entry per area
internal/investigate/ gives areas to agents, checks and compares their answers
internal/library/     makes sessions and setup searchable, with secrets hidden
internal/toolserver/  offers the library to an agent as read-only tools
internal/memory/      what cot remembers between runs
internal/finding/     what cot reports
internal/catalog/     community tools it may suggest
internal/agent/       loads sessions; one package per agent
internal/session/     what a session looks like, whichever agent it came from
internal/setup/       instructions, settings, skills and plugins
internal/behavior/    local checks, one file per detector
internal/shell/       splits command lines into commands
internal/ui/          logo, colors and layout of the output
internal/redact/      hides secrets and terminal control characters
internal/text/        writes counts and large numbers
internal/buildinfo/   version, set at link time
```

To look for something new, add a question or an area in `internal/area`. To count something new, write a `detector` in its own file in `internal/behavior`, add it to `detectors` and to an area, and test both what it should catch and what it should leave alone. To add an agent, implement `agent.Source`.

## Releasing

Push a `vX.Y.Z` tag. The release workflow runs the checks, then GoReleaser publishes archives for macOS, Linux and Windows to GitHub Releases. `install.sh` and `go install` use the new version at once. The [Homebrew tap](https://github.com/cot-intelligence/homebrew-tap) notices it within about half an hour and prepares a branch; merge that to update Homebrew.

## License

[AGPL-3.0](LICENSE)
