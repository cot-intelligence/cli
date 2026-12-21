# cot CLI

A lightweight, standalone version of [cot](https://github.com/cot-intelligence/cot), observability for AI coding agents. It is a single binary that runs on your machine and does not need the full cot app or its collector.

This is an early scaffold: `cot version` is the only command so far.

## Development

You need Go 1.21 or newer, which fetches the version in `go.mod` by itself, and [Just](https://just.systems). The linter and release tool run through `go run` at pinned versions, so there is nothing else to install.

```bash
just build          # bin/cot
just run version    # run from source
just check          # everything CI runs
just snapshot       # release archives in dist/, not published
```

## Layout

```
cmd/cot/              entry point: signals and exit code only
internal/cli/         one file per command, plus the root command
internal/buildinfo/   version, set at link time
```

To add a command, create `internal/cli/<name>.go` with a `new<Name>Cmd` function and register it in `internal/cli/root.go`.

## Releasing

Push a `vX.Y.Z` tag. The release workflow runs the checks, then GoReleaser publishes archives for macOS, Linux and Windows to GitHub Releases.

## License

[AGPL-3.0](LICENSE)
