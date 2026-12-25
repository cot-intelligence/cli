# Plan: cot lite

Status: in discussion, updated 2026-12-25. No features are built yet.

## What it is

You run `cot`. It reads your agent sessions and setup, works out what is costing you time, money or safety, and recommends specific fixes. It can apply a fix for you, and on the next run it tells you whether the fix worked.

It runs locally as one binary, with no collector, background process or account.

## What a run looks like

An invented example:

```
$ cot
Project: shop-api · last 30 days · 42 sessions (Claude Code 38, Codex 4)

 1  SECURITY   .env was read into context in 3 sessions
               Fix: block agents from reading .env files        cot apply 1
 2  COST       212 of 230 installed skills were never used
               Fix: turn off the unused ones                    cot apply 2
 3  WORKFLOW   You typed the same 4 release steps in 6 sessions
               Fix: add a release script                        cot apply 3
 4  INSTRUCTIONS  "use pnpm, not npm" was corrected 5 times
               Fix: add one line to CLAUDE.md                   cot apply 4

cot show 1 for the evidence · cot report for everything
```

Show the top few, ranked by impact. A long list gets ignored.

## How it works

1. **Collect.** Read sessions, instructions, skills, plugins, MCP servers, hooks and permission settings.
2. **Measure.** Fixed local checks find facts: cost, repeated commands, failures, unused extensions, risky actions. This step needs no AI and gives the same answer each time.
3. **Interpret.** An AI model reads the facts and selected excerpts, then explains causes and drafts fixes such as a script or an instruction line.
4. **Recommend.** Drop anything without evidence, rank the rest, and print it.
5. **Apply.** Show the exact change, and write it only after a yes.
6. **Recheck.** The next run compares before and after for each applied fix.

## What it collects

| | Claude Code | Codex | Cursor |
|---|---|---|---|
| Sessions | Yes | Yes | Yes, without tokens or timestamps |
| Instructions | `CLAUDE.md` | `AGENTS.md` | rules |
| Skills, plugins, MCP servers | Yes | Yes | Yes |
| Hooks and permissions | Yes | Yes | Yes |

The session row is based on sample files from one machine. The exact setup files for each agent still need checking against its documentation.

## What it recommends

| Area | Looks for | Recommends |
|---|---|---|
| Workflows | The same sequence of requests across sessions | A skill or a slash command |
| Scripts | The same commands run by hand, or the agent rebuilding the same helper | A script, with the file written out |
| Instructions | Corrections you repeat, facts the agent rediscovers, rules it ignores | An exact edit to `CLAUDE.md` or `AGENTS.md`, including lines to remove |
| Cost | Expensive models on simple work, poor cache use, repeated reads, unused skills and MCP servers | A settings change with an estimated saving |
| Productivity | Retry loops, abandoned work, long back-and-forth before a result | A better prompt, or a planning or testing step |
| Tools | A need that an existing plugin or tool already meets | That tool, with the reason and its risks |
| Security | Secrets in context, destructive commands, broad permissions, risky extensions | An immediate fix and a guardrail |

Every recommendation has five parts: what happened, the sessions that prove it, the fix, the expected gain, and how confident it is. Without session or setup evidence it is not shown.

## Name

**Decided 2026-12-25:** the command is `cot`, the same as the full app's. Most people will install one or the other. For anyone with both, the first on the PATH wins, so `cot doctor` reports when it finds a second `cot`, and the installer never overwrites one.

## Project or global

- Inside a project, `cot` analyses that project. Elsewhere, it analyses everything.
- `--global` and `--project <path>` choose explicitly.
- A fix goes where the problem is. A habit in one project changes that project's files; one seen across several changes your global setup.

## Commands

| Command | Does |
|---|---|
| `cot` | Analyse and print the top recommendations |
| `cot show <n>` | Evidence and the exact change |
| `cot apply <n>` | Preview, confirm, then write the change |
| `cot undo <n>` | Restore what `apply` changed |
| `cot dismiss <n>` | Stop suggesting it |
| `cot report` | Full report as Markdown or HTML |
| `cot doctor` | What was found and what could not be read |

Flags: `--since 30d` (default), `--agent`, `--only security`, `--no-ai`, `--json`.

The session list, usage tables and search from the first draft move to later. The analysis needs the same data, so they are cheap to add.

## The AI step

**Decided 2026-12-25:** use the coding agent the person already has, for example `claude -p`. `cot` never asks for an API key.

- Claude Code comes first. Codex follows once its command-line options are checked. Cursor is analysed, but whether it can run the AI step is unknown.
- With several agents installed, use the one with the most sessions in scope. `--with <agent>` overrides it.
- The run counts against the person's own plan limits or API bill, so say so before the first one.
- If the agent is signed out, over its limit or fails, print the local findings and say why the AI step was skipped.

- Local checks run first and always. With `--no-ai`, or with no agent installed, `cot` still reports those.
- Send a compact summary and short excerpts, never whole sessions. One test machine has 971 MB of Claude Code sessions.
- Mask secrets before anything is sent.
- The first time, say what will be sent, to which provider, and the spending cap. Then ask.
- Cap the spend per run, and print what the run used. Reuse results when nothing has changed.
- Keep these analysis runs out of the saved sessions, so `cot` never analyses itself.

Claude Code 2.1.347 lists flags for a budget cap, a fixed output format, no saved session, and no tools. They still need a real test. Codex is not checked.

## Applying fixes

**Decided 2026-12-25:** `cot` writes a fix itself, but only after showing the exact change and getting a yes.

- One yes covers one fix. There is no "apply everything" in the first version.
- Without a terminal to ask in, such as in CI, `apply` refuses to write.
- Show every file it will touch, and whether the change affects one project or all of them.
- If a file changed since the analysis, stop and ask for a new run.
- Merge into existing files and keep a backup. `undo` restores the original, but if the file was edited afterwards it shows the conflict instead of overwriting.
- In a git project, leave the change uncommitted so it can be reviewed.
- Some fixes stay manual, such as replacing an exposed key or installing a community tool. `cot` gives the steps and lets the person mark them done.

## Security: stopping repeats

Each finding gets two answers:

1. **Now:** what to clean up, such as replacing an exposed key. `cot` can explain this but not do it.
2. **Next time:** a guardrail in the agent's own settings, such as a permission rule or hook that blocks the action. An instruction in `CLAUDE.md` is only a request, so it never counts as a guardrail.

No tool can promise "never again". A guardrail blocks the patterns it covers, in agents that support blocking. `cot` states what is covered, tests the guardrail where it can, and flags any repeat on the next run.

## Recommending community tools

**Decided 2026-12-25:** share one list with the full cot, so each tool is reviewed once.

**That list does not exist yet.** The marketplace is unfinished work on cot's `feat/marketplace` branch, and its planned home, `cot-intelligence/marketplace`, is not on GitHub. Milestone 4 has to create it as a public repo that both products read.

- `cot` downloads the list, keeps a copy, and works without it. The download sends nothing about the person.
- The marketplace design covers skills and plugins. Other kinds, such as command-line tools and MCP servers, need the format to allow them.
- Recommend only from a reviewed catalogue. A model working from memory can invent packages or suggest abandoned ones.
- Each entry has its source, license, last review date and known risks.
- Tie each suggestion to a problem found in the person's own sessions.
- Say when something they already have would do.
- Never install automatically. Label any sponsored entry, or have none.

## Protecting the user

- Session files are read-only. Only `apply` and `undo` write to agent settings, instructions or project files.
- Text inside sessions is untrusted: a web page an agent once read could contain instructions. The AI step therefore gets no tools, and its output is checked before it is shown.
- A generated script is shown in full and never run by `cot`.
- Strip terminal control codes from printed text.
- `cot` keeps its own small folder for applied fixes, dismissals and past results. It never touches the full app's `~/.cot`.

## Getting the numbers right

- Count each Claude message once. In a test scan, adding every line gave 56.0M output tokens; counting each message once gave 19.1M.
- Check whether Codex counts are per turn or running totals before adding them.
- Show unknown prices as unknown, never as $0.
- Call costs and savings estimates. Subscribers do not pay per session.

## Code layout

```
cmd/cot/              entry point
internal/cli/         commands: flags in, output out
internal/agent/       reads each agent's sessions and setup
  claude/ codex/ cursor/
internal/session/     shared types for sessions and events
internal/setup/       shared types for instructions, skills, plugins, permissions
internal/check/       local checks, one file each
internal/advise/      AI step: build the request, check the answer
internal/recommend/   ranking, evidence, tracking results
internal/apply/       preview, write, back up, undo
internal/catalog/     reviewed community tools
internal/pricing/     model prices
internal/redact/      secret masking
internal/render/      terminal, Markdown, HTML and JSON output
```

Create each package when its milestone needs it.

## Milestones

1. **Local analysis of Claude Code.** Collect, measure, and print findings for cost, unused extensions, repeated commands and security. No AI. Done when each finding links to evidence that holds up when opened.
2. **AI recommendations.** Drafted instructions, scripts and workflows. Done when most suggestions from a few real projects are ones their owners would accept.
3. **Apply, undo, recheck.** Including security guardrails. Done when a fix can be applied, reversed exactly, and measured on the next run.
4. **Community catalogue.** Create the shared public list, starting small, with every entry reviewed. Until then, `cot` makes no community tool suggestions.
5. **Codex and Cursor**, then the first public release.

The main risk is generic advice. Milestone 2 decides whether the product is worth finishing, so test it on real projects before building further.

## Open questions

1. **Release.** The repo is private and carries cot's AGPL-3.0 license. A public release needs both confirmed. This can wait until milestone 5.
