# AGENTS.md: cot CLI

Guidance for AI coding agents working in `github.com/cot-intelligence/cli`. See `README.md` for the layout and commands.

- This is a standalone, lite alternative to the full cot app. It must work with nothing else installed: no calls to the cot collector and no code shared with the `cot` repo.
- The full app owns `~/.cot`, including its live database and `~/.cot/bin/cot`. Never read or write there.
- Run `just check` before calling a change done.
- Commands in `internal/cli` parse flags and print. Put feature logic in its own package under `internal/`, named for what it does.
- Write command output to `cmd.OutOrStdout()` and return errors instead of printing them or exiting. `Execute` owns the exit code.
- Test behavior, not the obvious. Comment only what the code cannot say.
- Don't commit unless asked.
