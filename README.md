<div align="center">

<img src="docs/logo.svg" width="264" alt="cot CLI">

**Get more out of Claude Code and OpenCode.**<br>
See what slows you and your agent down, and fix it with one key.

[![Release](https://img.shields.io/github/v/release/cot-intelligence/cli?style=flat-square&label=release&color=0F5B3E)](https://github.com/cot-intelligence/cli/releases) [![CI](https://img.shields.io/github/actions/workflow/status/cot-intelligence/cli/ci.yml?branch=main&style=flat-square&label=checks)](https://github.com/cot-intelligence/cli/actions/workflows/ci.yml) [![License](https://img.shields.io/badge/license-AGPL--3.0-0F5B3E?style=flat-square)](LICENSE)

[Install](#install) · [How it works](#how-it-works) · [Privacy](#privacy) · [cot.run](https://cot.run)

<img src="docs/demo.gif" width="830" alt="cot lists five things to fix. For each one it shows the problem and the exact lines it would add. Pressing Enter fixes them one by one, until all are fixed. A bar at the bottom shows each key as it is pressed.">

<sub>The real program, with invented projects and sessions. The bar at the bottom shows the keys being pressed.</sub>

</div>

You repeat yourself. The agent says "done" when it is not. It opens your `.env`. Every session, the same things, and nobody writes them down.

They are written down, though: Claude Code and OpenCode save every session on your machine. `cot` reads them, shows what keeps going wrong, and has the fix ready.

- **One look.** What happens, how often, and the exact lines that would change it.
- **One key.** Enter makes the change. Nothing to copy, and nothing to set up.
- **One way back.** `u` puts the file back exactly as it was, also days later.

## Install

```bash
brew install cot-intelligence/tap/cot-cli
```

Then run it:

```bash
cot
```

It works best with [Claude Code](https://claude.com/claude-code) or [OpenCode](https://opencode.ai) 2 installed. Without either you get the local checks only.

<details>
<summary><b>Install script</b>, for macOS and Linux</summary>

```bash
curl -fsSL https://raw.githubusercontent.com/cot-intelligence/cli/main/install.sh | sh
```

It downloads the latest release, checks it against the published checksums, and puts `cot` in `~/.local/bin`, also as `cot-cli`. It needs no `sudo`, and never replaces another program called `cot`. Set `COT_CLI_DIR` for another folder, or `COT_CLI_VERSION` for another version:

```bash
curl -fsSL https://raw.githubusercontent.com/cot-intelligence/cli/main/install.sh | COT_CLI_DIR=~/bin COT_CLI_VERSION=0.2.0 sh
```

</details>

<details>
<summary><b>Go</b>, for any system</summary>

With [Go](https://go.dev/dl/) 1.21 or newer:

```bash
go install github.com/cot-intelligence/cli/cmd/cot@latest
```

It ends up in `$(go env GOPATH)/bin`, which must be on your `PATH`.

</details>

<details>
<summary><b>Windows</b>, without Go</summary>

Download the zip file from [Releases](https://github.com/cot-intelligence/cli/releases) and put `cot.exe` in a folder on your `PATH`.

</details>

<details>
<summary><b>Update or remove</b></summary>

| Installed with | Update | Remove |
|---|---|---|
| Homebrew | `brew upgrade cot-cli` | `brew uninstall cot-cli` |
| Install script | Run it again | `rm ~/.local/bin/cot ~/.local/bin/cot-cli` |
| Go | Run it again | `rm "$(go env GOPATH)/bin/cot"` |

Fixes stay when you remove `cot`, so first undo any you no longer want. What it remembers is in the `cot-cli` folder of your user configuration folder.

</details>

## What it finds

| | For example | The fix |
|---|---|---|
| **Security** | The agent force-pushes without being asked, or opens your `.env` | A permission rule or a guard that blocks it, or asks you first |
| **Your habits** | You type "commit and push" after every change | A slash command that does it |
| **The agent's habits** | It says "fixed" without trying it | A rule in `CLAUDE.md` or `AGENTS.md` |
| **Cost** | It prints whole files, or one session runs for days | A limit on output, and a reminder to start a new session |
| **Clutter** | Hundreds of skills you never use | Hides them from the agent. You can still call them by name |

It looks at the last 30 days. These are patterns, not proof: press `w` to see where each one happened, and `x` if it is not useful to you.

## How it works

1. **Local checks** count what can be counted, in seconds.
2. **One of your coding agents investigates**, if you agree. You choose which, and it studies the sessions of all of them. Eight agents each study one area.
3. **Every finding is challenged.** Another agent, which did not write it, tries to prove it wrong: is it true, does it keep happening, did you ask for it, does it do harm, and does the fix end it? What does not hold up is left out. If only the fix is off, it is corrected, and challenged again.
4. **It takes two runs.** Agents judge differently each time, so a finding appears once it held up in two runs in a row, and goes only after two in a row speak against it. The first time, both happen at once. After that, the second look at something new comes the next time you start `cot`, and is much quicker. What `cot` counted itself needs one, and a danger shows at once, marked "Not certain".
5. **`cot` checks their work.** Quotes must really exist, a permission rule must catch something that happened, and a fix must be safe to make. A session and its forks count as one conversation.
6. **It remembers.** Next time it opens with what it knows, and only investigates again when there is enough new to see.

A fix only ever adds something. It never loosens a permission, and leaves a file alone if it does not understand it. Community tools are the exception: Enter opens their page, and you decide.

Permission rules and guards are enforced by the agent's program. Rules in `CLAUDE.md` and `AGENTS.md` are requests, which the agent can still ignore, so `cot` only uses them when nothing stronger fits. All of them apply from your next session.

Guards come with `cot`. Agents can suggest one by name, but never write or change one:

| Guard | What it does |
|---|---|
| `remote-script` | Asks you before a download goes straight into a shell |
| `secret-in-command` | Asks you before a command runs with a key or token in it |
| `long-session` | After a conversation is cut down, has the agent suggest a new session for a new task |
| `short-output` | Limits command output to 10,000 characters. The rest goes to a file that the agent can search |

The first three are hooks in Claude Code's settings that run `cot` for a moment. They send nothing, and do nothing once `cot` is removed. They catch common cases, not every trick, so they do not replace care.

### Any harness, all sessions

`cot` alone first asks three things: which project, whose sessions, and who analyzes them. Your usual choices are filled in, so Enter is enough. To change one, go to it and press Enter for a list. Type to search it. By default it studies the sessions of every coding agent together. Which one does the analysis is a separate choice, and you can change its model in the settings. Today that is Claude Code or OpenCode.

Whichever you choose gets `cot`'s read-only tools and none of your plugins, servers and instructions. The answers are only as good as the model, and small ones may fail. If your plan runs out, the next start goes on with the rest. OpenCode studies one area at a time, since a whole investigation can use up a small plan, such as five hours of OpenCode Go.

### Fixes in OpenCode

A fix goes where the habit was seen: into the setup of Claude Code, of OpenCode, or of both. One `u` takes all of it back. What is different for OpenCode:

- **Permission rules** are written in OpenCode's own form, and need OpenCode 2. The last rule that matches wins there, so `cot` never adds one that would loosen what you block.
- **Hooks of guards** do not exist there. OpenCode gets the same as an instruction, which it can ignore. `short-output` is a real limit in both.
- **A config with comments** is left alone. Hiding unused skills works for Claude Code only.

## Privacy

- **No account, no background process, no telemetry.** It runs when you run it.
- **Local checks send nothing.** Use `--no-ai` to keep everything on your machine.
- **When a coding agent investigates,** it can read all your sessions, whichever agent they are from. The parts it reads go to its AI provider, and count against your plan or API bill. With Claude Code that is Anthropic, with OpenCode the provider of the model you choose. `cot` says who it is, before you start, and asks once for each harness. OpenCode saves its investigation as a session, which `cot` deletes again.
- **The agents can only read,** through `cot`'s own tools. They get no shell, files or network.
- **Values that look like secrets are hidden,** but it cannot recognize every secret. Check output before you share it.

## Usage

| Key | Does |
|---|---|
| `enter` | Fix it |
| `u` | Undo |
| `x` | Not useful: do not show it again |
| `w` | Show everything, with where it was seen |
| `↑` `↓` | Choose |
| `tab` | Settings, and back |
| `q` | Quit |

The settings hold what counts for every run: the analysis harness (or none), its model, how far back to look, and the limits for each agent and for a whole run. You can also bring back findings you hid. A flag overrules a setting for one run.

Inside a git project, `cot` suggests that project. Anywhere else it suggests everything. With any option it does not ask, and starts right away.

<details>
<summary><b>Options</b></summary>

| Flag | Does |
|---|---|
| `--global` | Look at every project |
| `--project <dir>` | Look at the project in that directory |
| `--since 7d` | How far back to look, in days or weeks. The default is `30d`, or what you set |
| `--sessions opencode` | Whose sessions to look at: `claude`, `opencode` or `all`. Each has results of its own |
| `--harness opencode` | Which coding agent investigates in this run: `claude` or `opencode` |
| `--no-ai` | Do not start agents. Saved results are still shown |
| `--ai` | Let the harness investigate all sessions without asking, also from a script |
| `--fresh` | Investigate everything again, not only after 20 new messages |
| `--budget 1` | Spending limit for each agent, in dollars at API prices |
| `--run-budget 5` | Spending limit for the whole run, in dollars at API prices. The default is 10 |
| `--model sonnet` | Model that it uses, written as the harness does. For OpenCode that is `provider/model` |
| `--json` | Print JSON |

</details>

<details>
<summary><b>In scripts</b></summary>

Outside a terminal, `cot` prints a short list. `cot show <name>` prints one finding, `cot dismiss <name>` hides one, and `cot doctor` shows what it can read.

</details>

<details>
<summary><b>Local checks</b></summary>

| Name | Habit |
|---|---|
| `secret-read` | The agent opens files that usually hold secrets |
| `secret-typed` | The agent types keys or tokens into commands |
| `risky-command` | The agent runs commands that can destroy work |
| `remote-script` | The agent runs scripts straight from the internet |
| `repeated-failure` | The agent repeats a failing step without changing anything |
| `unchecked-edits` | The agent changes code and stops without checking it |
| `long-output` | The agent reads very long command output |
| `go-aheads` | You keep telling the agent to go on |
| `repeated-request` | You type the same request in several sessions |
| `overlong-session` | You stay in one session until it no longer fits |
| `unused-skills` | You have skills installed that are never used. Only with every project in view |

Security habits are reported the first time. The others need at least three sessions, except `unused-skills`, which needs a history of ten. `unchecked-edits` must also happen in at least one in five turns that change code.

When a case is unclear, `cot` stays quiet rather than raise a false alarm, so it can miss some. Token counts are estimates. A danger that a local check counted is never left out: if the challenge raises a doubt, you see both.

</details>

## cot and cot CLI

| | cot CLI | [cot](https://github.com/cot-intelligence/cot) |
|---|---|---|
| **What it is** | A command you run now and then | A dashboard that runs in the background |
| **Looks at** | Saved Claude Code and OpenCode sessions | Live activity of many coding agents |
| **Good for** | Better habits, with fixes ready to make | Watching what your agents do |

### If you have both

Both have a command called `cot`, but no command means two things. `cot` opens this one, and `cot up`, `cot status` and the app's other commands are passed on to the app. When you have the app, `cot --help` lists those too. The app's own hooks use its full path, so they keep working.

If plain `cot` only prints a list of the app's commands, your app is too old to open this one. Run `cot-cli`, which is the same program, and press Enter on the first item: it adds an alias to your shell, so that `cot` opens this in every new terminal. Updating the app works too.

## Contributing

[CONTRIBUTING.md](CONTRIBUTING.md) explains how to build it and where everything is.

## License

[AGPL-3.0](LICENSE)
