# AGENTS.md: cot CLI

Guidance for AI coding agents working in `github.com/cot-intelligence/cli`. See `CONTRIBUTING.md` for the layout and commands.

- This is a standalone, lite alternative to the full cot app. It must work with nothing else installed: no calls to the cot collector and no code shared with the `cot` repo.
- The full app owns `~/.cot`, including its live database and `~/.cot/bin/cot`. Never read or write there. Passing one of its commands on to `~/.cot/bin/cot` is the only exception.
- Run `just check` before calling a change done.
- Session files are read-only and private. Never commit a real one: write small invented ones for tests.
- Anything that may quote a session goes through `internal/redact` in the package that produces it, so that callers get text that is safe to show. `behavior.Analyze`, `library` and `investigate` do this.
- Agents judge, code verifies. Whatever an agent returns is untrusted: check it in `internal/investigate` before it is shown or saved. An agent can never remove a local security finding.
- Nothing is shown before it was challenged. `investigate.Area` ends with that step, so do not add a way around it. In doubt a finding goes, except for a danger: that stays with the doubt, unless a quote that exists speaks against it.
- One opinion neither shows a finding nor takes it away: `settle.go` keeps count, over runs. So nothing else may drop one on the word of a single agent.
- What code can tell, an agent does not have to: give it as a fact in `challenge.go`. Count conversations (`Session.Conversation`), not sessions, or a fork makes a habit out of one occasion.
- The investigating agent gets `cot`'s read-only tools and nothing else. Never add a tool that writes, runs or fetches.
- Tests never start a real agent. Use a fake `investigate.Runner`.
- A false alarm costs more than a miss. Every detector needs tests for look-alikes it must ignore, and a check against real sessions before it ships.
- Only `internal/agent` knows an agent's file format. Everything else works on `internal/session`.
- Tests must not read the machine's own sessions. Pass an `analysis.Machine`, as `internal/cli` tests do.
- `internal/ui` is the only place that knows about colors and widths. No emoji, gradients, side bars or animation, and nothing that only color tells apart.
- The logo is drawn in `internal/ui/logo.go`. Every page starts with it, through `Screen.Header` or `Screen.Masthead`, in the same place. Use only characters that every terminal font has, and look at a change in a wide, an 80 by 24 and a light terminal, with full color and with 256 colors.
- Never be silent for more than a second: say what is happening with `ui.Status` or `ui.Progress`. Both show facts, such as a count or a clock, and never a spinner.
- Keep it simple to use: `cot` alone must be enough. Never make someone type a command or remember a name to go on. A command that is printed for scripts repeats the scope flags. The full app has a `cot` too: never add a subcommand that it has (`cot` without arguments prints them there), and hand those over (`internal/cli/handover.go`).
- One look and one key: a finding is only worth showing with a fix that `cot` can make itself. Only `internal/change` writes to a person's setup. It only adds, only makes settings stricter, and undo restores the file byte for byte; keep the tests that prove it.
- `change.AddLine` writes to the file of a shell. Only cot's own code may call it, with a line that it made itself (`internal/cli/command.go`). `change.Check` refuses the kind `alias`, so that no agent can get there.
- A fix is written by an agent that read untrusted text. `change.Check` decides what is allowed; never bypass it. Test a new kind of permission rule with Claude Code itself: "Bash(git push*--force*)" misses "git -C dir push --force".
- Try changes on a copy of a setup, with HOME pointing to it, never on the real one.
- A guard (`internal/guard`) is code that we ship. An agent picks one by name and never writes, configures or describes it. A guard only asks or informs, never allows; says nothing when it does not understand its input; and is tried with Claude Code itself before it ships.
- Prefer a fix that Claude Code enforces. An instruction in `CLAUDE.md` is the last resort: it is read in every session, and can be ignored.
- Agents describe, code counts. A number that an agent wrote is never shown.
- Commands in `internal/cli` parse flags and print. Feature logic belongs in `internal/analysis` or its own package under `internal/`, named for what it does.
- Prefer deep packages: a small interface with a lot behind it. Add an interface type only when two things implement it.
- Write command output to `cmd.OutOrStdout()` and return errors instead of printing them or exiting. `Execute` owns the exit code.
- Test through a package's public functions, not its internals: detectors through `behavior.Analyze`, commands through `run`. For a bug, write the failing test first.
- Test behavior, not the obvious. Comment only what the code cannot say.
- `install.sh` and the Homebrew tap rely on the names of the release archives. Change them together.
- `docs/demo.gif` shows the real program with invented sessions. Never record a real setup.
- Don't commit unless asked.
