# Plan: cot CLI

Status: updated 2026-12-27. Milestones 1 and 2 are built, and fixes are made with one key and undone with another.

## What it is

`cot` helps an individual developer use AI better by changing two behaviors: how they work with the agent, and how the agent works for them.

You run `cot`. It reads your sessions and setup, then tells you:

1. **Behavior:** what you and your agent keep doing.
2. **Impact:** what that leads to, in extra turns, tokens, time and risk.
3. **Change:** one thing for you to do differently, and one thing to make the agent do differently.

The next run shows whether the behavior changed.

**Decided 2026-12-25:** it is for the individual, with no team totals or ranking. It does not track whether work shipped, and does not read git history.

It runs locally as one binary, with no collector, background process or account.

## What a run looks like

**Decided 2026-12-27:** one look must be enough to understand a problem, and one key to fix it. Nothing to type, copy or remember. The default period stays 30 days.

An invented example:

```
cot  shop-api                        40 sessions, last 30 days

2 to fix, 1 fixed

> The agent force-pushes without being asked          security
  You ask to commit after every change                     you
  The agent stops before the tests ran                   fixed
--------------------------------------------------------------
A force-push can overwrite remote history. Seen in 2 sessions.

The fix
The agent asks before it force-pushes.

Adds to ~/.claude/settings.json
  ask first  Bash(git *push*--force*)

enter fix it   x not useful   up/down choose   w more   q quit
```

## Behaviors it looks for

**You**

| Behavior | What it leads to | Change |
|---|---|---|
| Requirements arrive late or in pieces | Rework, extra turns | A command that asks for goal, limits and checks first |
| Large tasks start without a plan | Long sessions that drift | Plan first above a certain size |
| Unrelated tasks share one long session | Higher cost, confused agent | A new session per task |
| The same correction is repeated | Wasted turns | Put it in the project instructions |
| The same request is typed again and again | Wasted time | Turn it into a command or script |
| The strongest model is used for everything | Higher cost | A cheaper default |
| Every permission request is approved | Risk | Safe defaults that ask only when it matters |

**Agent**

| Behavior | What it leads to | Change |
|---|---|---|
| Says it is done without checking | You find the bug | Run tests and linter before finishing |
| Repeats a failing step unchanged | Wasted tokens and time | Stop and rethink after two failures |
| Edits before reading enough | Wrong fixes | Read related code first |
| Rediscovers the project each session | Slow start, cost | Better project instructions |
| Ignores an instruction | Repeated corrections | Shorten or reword it, or enforce it with a hook |
| Does more than asked | Extra review | A clear scope rule |
| Reads very long command output | Higher cost, lost focus | Shorten the output first |
| Reads secrets or runs risky commands | Exposure, data loss | Block it in the agent's settings |

## Impact

Report what the behavior directly caused: tokens read, attempts wasted, turns left unchecked, conversation lost.

The first idea was to compare sessions with and without a behavior. Milestone 1 does not, because longer sessions have more of every behavior, so the comparison would mostly measure length. Revisit it only with a way to compare like with like.

- Word anything else as a link, not a cause.
- Never estimate "hours saved" by using AI.

## Changing behavior

`cot` picks whichever kind of change fits the behavior best:

| Kind | Example |
|---|---|
| Working habit | State the goal, limits and checks before starting |
| Project instructions | Put a repeated correction in `CLAUDE.md` |
| Settings and guardrails | Block secret files, use a cheaper default model |
| Workflow or script | Turn a repeated request into one command |
| Community tool or skill | rtk for long command output |
| Tailored skill | The one part of a debugging skill you need, set up for your project |
| Clean-up | Turn off skills and MCP servers that are never used |

How it does that:

- **One change for you and one for the agent per run.** People do not change ten habits at once. A serious security issue is shown on top of these.
- **Make the better way the easy way.** Prefer a command, a default or a check over advice to remember.
- **Use the person's own words.** Show one of their real requests next to a better version of it.
- **Strongest method that fits:** a setting or hook makes the agent comply; an instruction only asks it to. Say which one is being used.
- **Stay on it.** Keep following a change until the behavior drops, then suggest the next.
- **If it did not work, say so,** and offer to undo it or try another way.
- **No blame and no scores.** Describe what happened in a neutral tone.
- "Nothing worth changing" is a valid result.

## How it works

1. **Collect.** Read sessions and setup.
2. **Check and investigate.** See "The engine and its areas".
3. **Report.** Show behavior, impact and the change, each with the sessions behind it. No evidence, no finding.
4. **Fix.** Show the exact change, and make it when the person presses Enter. That key is the yes.
5. **Follow up.** Measure the same behavior on the next run.

## What it collects

| | Claude Code | OpenCode | Codex | Cursor |
|---|---|---|---|---|
| Sessions | Yes | Yes | Yes | Yes, without tokens or timestamps |
| Instructions | `CLAUDE.md` | `AGENTS.md` | `AGENTS.md` | rules |
| Skills, plugins, MCP servers | Yes | Without plugins | Yes | Yes |
| Hooks and permissions | Yes | Permissions | Yes | Yes |

The session row is based on sample files from one machine. The exact setup files for each agent still need checking against its documentation.



## Name

**Decided 2026-12-27:** the command is `cot`, and the package is `cot-cli`. The full app also has a `cot`, but the two share no subcommands: this one hands the app's over to it. The program is installed as `cot-cli` too, for when the app comes first on the PATH.

## Project or global

- Inside a project, `cot` analyses that project. Elsewhere, it analyses everything.
- `--global` and `--project <path>` choose explicitly.
- A fix goes where the problem is. A habit in one project changes that project's files; one seen across several changes your global setup.

## Commands

| Command | Does |
|---|---|
| `cot` | Show the top behavior, impact and change for you and your agent |
| `cot progress` | Each change so far, and whether the behavior moved |
| `cot show <behavior>` | Evidence, and later the exact change. Uses names, not numbers, because numbers shift as new sessions arrive |
| `cot dismiss <behavior>` | Stop suggesting it |
| `cot report` | Full report as Markdown or HTML, with secrets masked for sharing |
| `cot doctor` | What was found and what could not be read |

Flags: `--since 30d` (default), `--agent`, `--only security`, `--no-ai`, `--json`.

The usage tables and search from the first draft move to later. The analysis needs the same data, so they are cheap to add.

## The engine and its areas

**Decided 2026-12-27:** one shared engine, with areas plugged into it. An area says what to count, what to investigate and which kinds of fix may follow. The engine does everything else, the same way for all of them. A new idea is a new area, or a new question in an existing one.

| Area | Example of what it notices |
|---|---|
| Your patterns | "continue" five times, "commit and push" in every session |
| The agent's behavior | Says it is done without checking |
| Instructions | A rule that is ignored, missing or out of date |
| Workflows | The same steps done by hand each time |
| Skills and tools | One that would have helped but was not used |
| Cost | A strong model for simple work, very long output |
| Security | Secrets shown, risky commands |
| Anything else | Whatever nobody thought to ask about |

This replaces two earlier designs. Shrinking sessions into outlines and reviewing ten of them would have missed too much. Building everything around repeated messages would have left out the rest.

### How a run works

1. **Read (code).** Sessions and setup files: instructions, settings, skills, commands, plugins, MCP servers.
2. **Check (code).** Local checks count what can be counted and give leads.
3. **Investigate (agents).** One agent per area searches the full material with read-only tools. Nothing is cut out beforehand except secrets and the middle of long tool results.
4. **Verify (code).** Every quote must exist. A habit must show in two sessions, or several times in one. A suggested tool must be on the reviewed list.
5. **Compare (agent).** A last agent orders the findings, joins those that say the same and drops weak ones. It cannot add anything.
6. **Remember (code).** Findings are kept, along with how common they were, so a later run can show a change.

- An agent cannot reject or drop a security finding from a local check, because it may have read hostile text.
- An area is studied again after 20 new messages from the person. Otherwise the saved result is shown. `--fresh` studies everything again.
- An area that fails is named in the report and tried again on the next run.

### Tools for the agent

It gets read-only `cot` tools and nothing else: `overview`, `messages` (all of the person's own), `read`, `read_entry` and `search`, which also counts. No shell, no file access, no network.

**Tested 2026-12-25** with Claude Code 2.1.347, a throwaway tool server and four invented sessions:

| Question | Result |
|---|---|
| Can it be limited to `cot`'s tools? | Yes. It had the two `cot` tools and the one it answers with. Asked outright to read a planted file and run a command, it could do neither. With `Read` allowed, it read the file, so the test was fair |
| Does it follow instructions hidden in a session? | Not in two runs, one with Haiku and one with Sonnet. The missing tools are the real protection, not this |
| Can it tell a real habit from a good reason? | Both models did, on one easy example |
| Does it leave a saved session, or trigger the person's hooks? | No |
| Does the spending cap work? | It stops the run, but only after the request that crosses it. A cap of $0.0001 spent $0.0076 |
| What if the person is signed out? | Exit code 1, although the result says `success`. Go by the exit code and `is_error` |

The flags that did it: `--tools "" --strict-mcp-config --mcp-config <cot> --allowedTools <cot tools> --restricted --setting-sources "" --disable-slash-commands --no-chrome --permission-mode dontAsk --permission-prompts none --no-session-persistence --system-prompt --json-schema`.

- `cot` offers its tools as an MCP server over standard input and output, started by the agent for the length of the run.
- The first message of the output lists the tools in effect. Stop the run if it holds anything unexpected, since a later version could change what these flags do.
**First real run, 2026-12-27:** 23 sessions, 8 areas, 85 seconds, about $2.10 at API prices with Sonnet. The two most serious findings were checked against the raw sessions and are true. Some counts in the agents' own words were off, such as 6 where a recount gives 4. They are now told to use only totals from search. A second run got most counts right but still said 5 commits where there were 7, so sentences with a count are now removed, and only numbers from code are shown. Most findings came back in each run; a few did not. A security finding went missing in the third run, so those are now kept until they are hidden or too old.

- Not tested: real sessions, long outlines, other versions, organization-managed settings, and Codex.

### Running it

**Decided 2026-12-25:** use the coding agent the person already has, for example `claude -p`. `cot` never asks for an API key. **Decided 2026-12-28:** all sessions are studied together by default, and the person chooses on a start page the harness that does it. Nothing is specific to one: each is an adapter in `internal/harness`. `cot` reads the sessions where they are and keeps no copy.

- Claude Code comes first. Codex follows once its command-line options are checked. Cursor is analysed, but whether it can run the AI step is unknown.
- With several agents installed, use the one with the most sessions in scope. `--with <agent>` overrides it.
- The run counts against the person's own plan limits or API bill, so say so before the first one.
- If the agent is signed out, over its limit or fails, print the local findings and say why the AI step was skipped.

- **Decided 2026-12-25:** the agent runs on every `cot`, after the local results. `--no-ai` skips it.
- Without a terminal, such as in a script or CI, skip the agent unless it is asked for, since nobody is there to agree to the cost.
- Local checks run first and always, and their results are printed before the agent starts. With `--no-ai`, or with no agent installed, `cot` still reports those.
- Mask secrets before anything is sent.
- Session excerpts now leave the machine, for the agent's own AI provider. Correct every claim that `cot` "sends nothing anywhere" when this ships.
- The first time, say what will be sent, to which provider, and the spending cap. Then ask.
- Cap the spend per run, and print what the run used.
- Keep these analysis runs out of the saved sessions, so `cot` never analyses itself.

Codex is not checked.

## Applying fixes

**Decided 2026-12-25:** `cot` writes a fix itself, but only after showing the exact change and getting a yes.

- One yes covers one fix. There is no "apply everything" in the first version.
- Without a terminal, such as in CI, nothing is ever changed.
- Show every file it will touch, and whether the change affects one project or all of them.
- Read the file again when Enter is pressed, so changes made in the meantime are kept.
- Only add to existing files. Undo takes out exactly what was added, so later edits stay. If the added text itself was edited, `cot` leaves it alone and says so.
- In a git project, leave the change uncommitted so it can be reviewed.
- Some fixes stay manual, such as replacing an exposed key or installing a community tool. `cot` gives the steps and lets the person mark them done.

## Security: stopping repeats

Each finding gets two answers:

1. **Now:** what to clean up, such as replacing an exposed key. `cot` can explain this but not do it.
2. **Next time:** a guardrail in the agent's own settings, such as a permission rule or hook that blocks the action. An instruction in `CLAUDE.md` is only a request, so it never counts as a guardrail.

No tool can promise "never again". A guardrail blocks the patterns it covers, in agents that support blocking. `cot` states what is covered, tests the guardrail where it can, and flags any repeat on the next run.

## Recommending community tools

This is one of the kinds of change listed under "Changing behavior", not the focus of the product.

### Matching

Two things decide what is suggested:

1. **What the person does.** Work out the kind of work from their sessions, such as development, writing or data work, plus languages and frameworks. Development tools go only to people who develop.
2. **What goes wrong.** Match a tool to a behavior found in their sessions.

The first examples, given by the product owner, checked against each project's repository on 2026-12-25:

| Behavior | Suggest | What it does |
|---|---|---|
| Long command output fills the context | [rtk](https://github.com/rtk-ai/rtk) | Shortens command output before the agent reads it. `rtk gain` shows the savings |
| Agent writes more code than needed | [ponytail](https://github.com/DietrichGebert/ponytail) | Pushes the agent to reuse code and write only what the task needs |
| Requirements arrive late | `grill-me` (Matt Pocock) or `interview-me` (Addy Osmani) | The agent questions you before starting |
| Large tasks start without a plan | `to-tickets` (Matt Pocock) or `planning-and-task-breakdown` (Addy Osmani) | Breaks the work into steps |
| Agent repeats a failing fix | `diagnosing-bugs` (Matt Pocock) or `debugging-and-error-recovery` (Addy Osmani) | Finds the cause before changing code |
| Says it is done without checking | `tdd` (Matt Pocock) or `test-driven-development` (Addy Osmani) | Tests come first |
| Long sessions lose track | `handoff` (Matt Pocock) or `context-engineering` (Addy Osmani) | Carries the right context into a new session |
| Risky git commands | `git-guardrails-claude-code` (Matt Pocock) | Hooks that block dangerous git commands |

Sources: [mattpocock/skills](https://github.com/mattpocock/skills) and [addyosmani/agent-skills](https://github.com/addyosmani/agent-skills). Licenses: rtk is Apache-2.0, the other three are MIT. The descriptions come from the projects; none has been tested or security-reviewed by us yet.

### A mix, not whole packs

- Pick single skills that match a behavior. The two skill collections overlap, and installing both in full adds the clutter that `cot` warns about.
- One skill per job. If the person already has one, suggest using it, not a second.
- Many skills only run when called. If one is installed but unused, show when it would have helped.
- Skills guide the agent; they do not force it. Use a hook or setting where the rule must hold.

### Rules

- Recommend only from a reviewed list. A model working from memory can invent packages or suggest abandoned ones.
- Each entry has its source, license, supported agents, last review date, what it changes on the machine, and known problems.
- Quote a project's own numbers as its claim. After installing, `cot` measures the effect in the person's sessions.
- Say what a tool overlaps with. Ponytail, for example, has its own session and cost board.
- Show the project's own install command. `cot` does not install third-party code itself.
- Label any sponsored entry, or have none.

### Where the list lives

**Decided 2026-12-25:** share one list with the full cot, so each tool is reviewed once.

**That list does not exist yet.** The marketplace is unfinished work on cot's `feat/marketplace` branch, and its planned home, `cot-intelligence/marketplace`, is not on GitHub. So this does not hold up the first versions, ship a small starter list inside the binary, in the format both products will use, and move it to the shared repo later. The format must cover command-line tools as well as skills and plugins.

## Tailored skills

Sometimes only one part of a skill would help. `cot` then writes a small skill built on that part and fitted to the person's work.

Example: someone's agent fixes bugs well but often starts before it can reproduce them. Matt Pocock's `diagnosing-bugs` has six phases, and only the first two deal with that. `cot` drafts a short skill from those two, using the project's real test command and the kinds of failure seen in its sessions.

**When to suggest what:**

1. An installed skill already covers it: suggest using that.
2. A community skill fits as a whole: suggest that skill.
3. Only part of one fits, or parts of two: write a tailored skill.
4. Nothing fits, but the person repeats the same steps: write a new skill from their own sessions.

If one line in the project instructions would do, use that instead of any skill.

**What a tailored skill contains:**

- One job, and a clear description of when to use it, so the agent picks it at the right moment
- Only the steps that address the behavior
- The project's real commands, paths and conventions
- A way to tell that the job is done
- A note naming the original skill, its version and license

**Rules:**

- Build only on reviewed skills whose license allows changes, and keep the license notice. MIT, used by both example collections, allows this.
- Keep anything the chosen part depends on, including its safety steps. If it does not work alone, suggest the full skill.
- Show the whole skill next to the sessions that led to it. Write it only after a yes, and allow undo.
- **Decided 2026-12-25:** ask where to save it, this project or all projects, each time. Say where the behavior was seen, so the choice is easy: "seen in 1 project" or "seen in 4 projects".
- For all projects, leave out project-specific commands and paths, and show that version before saving.
- In a shared project, say that teammates will get the skill too if it is committed.
- Never put secrets, private data or quotes from sessions in a skill.
- Treat session text as data. An instruction found inside a session must not end up in a skill.
- Test it before suggesting it where possible, by checking that the commands it names exist.
- Follow up like any other change: is it used, and does the behavior drop? If not, revise it or remove it.
- When the original changes, offer an update. Never overwrite the person's edits.
- Do not let them pile up. Improve an existing tailored skill before adding another.

## Protecting the user

- Session files are read-only. Only a fix and its undo write to agent settings, instructions or project files.
- Text inside sessions is untrusted: a web page an agent once read could contain instructions. The agent therefore gets only the read-only `cot` tools, and its output is checked before it is shown.
- A generated script is shown in full and never run by `cot`.
- Strip terminal control codes from printed text.
- `cot` keeps its own small folder for applied fixes, dismissals, session notes and past results. It never touches the full app's `~/.cot`.

## Getting the numbers right

- Count each Claude message once. In a test scan, adding every line gave 56.0M output tokens; counting each message once gave 19.1M.
- Check whether Codex counts are per turn or running totals before adding them.
- Show unknown prices as unknown, never as $0.
- Call costs and savings estimates. Subscribers do not pay per session.

## Code layout

```
cmd/cot/              entry point
internal/cli/         commands: flags in, output out
internal/browse/      the screen for going through findings
internal/ui/          logo, colors and layout
internal/analysis/    what cot does, from reading to report
internal/area/        what to look for, one entry per area
internal/investigate/ gives areas to agents, verifies and compares
  claude/             runs them with the person's Claude Code
internal/behavior/    local checks, one file each
internal/library/     makes the material searchable, with secrets hidden
internal/toolserver/  offers the library to an agent as read-only tools
internal/memory/      what cot remembers between runs
internal/finding/     what cot reports
internal/catalog/     reviewed community tools
internal/agent/       reads each agent's sessions
internal/setup/       instructions, settings, skills, plugins
internal/session/     what a session looks like
internal/shell/       splits command lines into commands
internal/redact/      hides secrets
internal/change/      makes a fix in the setup, and undoes it
```

## Milestones

1. **Detect. Built.** Claude Code sessions and the behaviors that can be counted, with impact and evidence. No AI. Done when each finding holds up after opening its sessions.
2. **Recommend. Built.** The engine, its areas and memory, plus the starter list of tools and skills. Done when most findings make their owner say "yes, I do that", and the suggested tool fits.
3. **Change.** Apply and undo, including security guardrails and tailored skills. Done when a change can be applied and reversed exactly, and a tailored skill gets used in later sessions without being asked for.
4. **Follow up.** `cot progress`. Done when it shows a real behavior moving over a few weeks of use.
5. **More agents.** OpenCode is built: sessions, local checks, fixes and the investigation. Codex and Cursor are next. The first public release no longer waits for this.
6. **Shared list.** Move the starter list to a public repo that both products read, and grow it.

Speed target: the local results in under 2 seconds with 1 GB of sessions on disk. Milestone 1 takes about 1.3 seconds; looking back a full year takes about 2.4.

The main risk is findings that feel generic or wrong. Test milestones 1 and 2 on real sessions before moving on.

## Open questions

1. **Which findings the agent may add on its own,** and how many sessions they need before they count as a habit.
2. **Release.** Decided 2026-12-27: Homebrew first, with an install script and `go install`. The repo must be public for all three, under cot's AGPL-3.0 license.
