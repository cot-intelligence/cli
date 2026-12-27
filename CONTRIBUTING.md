# Contributing

Issues and pull requests are welcome. [AGENTS.md](AGENTS.md) has the rules that keep `cot` safe and simple; they hold for people as well as for coding agents. [docs/plan.md](docs/plan.md) says where it is going.

Never put a real session in an issue, a test or a pull request. They hold more private details than you expect.

## Development

You need Go 1.21 or newer, which fetches the version in `go.mod` by itself, and [Just](https://just.systems). The linter and release tool run through `go run` at pinned versions, so there is nothing else to install.

```bash
just build          # bin/cot
just run --global   # run from source
just check          # everything CI runs
just snapshot       # release archives in dist/, not published
```

## Layout

```
cmd/cot/              entry point: signals and exit code only
internal/cli/         commands: flags in, output out
internal/browse/      the screen: one look, one key
internal/change/      makes a fix in the person's setup, and undoes it
internal/guard/       protections that come with cot, such as hooks
internal/analysis/    what cot does, from reading to report
internal/area/        what to look for, one entry per area
internal/investigate/ gives areas to agents, challenges, checks and compares their answers
internal/permission/  tells what a permission rule matches
internal/library/     makes sessions and setup searchable, with secrets hidden
internal/toolserver/  offers the library to an agent as read-only tools
internal/memory/      what cot remembers between runs
internal/finding/     what cot reports
internal/catalog/     community tools it may suggest
internal/harness/     the coding agents that cot works with, one adapter each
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

To look for something new, add a question or an area in `internal/area`. To count something new, write a `detector` in its own file in `internal/behavior`, add it to `detectors` and to an area, and test both what it should catch and what it should leave alone. To add a coding agent, write an adapter in `internal/harness`: how to read its sessions (`agent.Source`), where its fixes go (`change.Target`), and how to start it with only `cot`'s tools (`investigate.Runner`).

## Releasing

Push a `vX.Y.Z` tag. The release workflow runs the checks, then GoReleaser publishes archives for macOS, Linux and Windows to GitHub Releases. `install.sh` and `go install` use the new version at once. The [Homebrew tap](https://github.com/cot-intelligence/homebrew-tap) notices it within about half an hour and prepares a branch; merge that to update Homebrew.

## License

[AGPL-3.0](LICENSE)
