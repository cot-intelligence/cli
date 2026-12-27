#!/bin/sh
# Installs the cot CLI on macOS and Linux: downloads a release, checks it against
# the published checksums, and puts the program in a folder of your own. Its
# command is cot, and also cot-cli in case you have another cot.
#
#   COT_CLI_DIR      where to put it, ~/.local/bin by default
#   COT_CLI_VERSION  which version, the latest by default
set -eu

releases="https://github.com/cot-intelligence/cli/releases"

fail() {
	echo "cot-cli was not installed: $*" >&2
	exit 1
}

fetch() {
	curl --proto '=https' --proto-redir '=https' --tlsv1.2 -fsSL "$@"
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1"
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1"
	else
		fail "sha256sum or shasum is needed to check the download"
	fi | cut -d ' ' -f 1
}

# Everything is in a function, so that half a download of this script does nothing.
main() {
	for tool in curl tar; do
		command -v "$tool" >/dev/null 2>&1 || fail "$tool is needed"
	done

	case "$(uname -s)" in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "there is no download for $(uname -s) here; see $releases" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "there is no download for $(uname -m)" ;;
	esac

	version="${COT_CLI_VERSION:-}"
	if [ -z "$version" ]; then
		# The address of the latest release ends in its tag.
		latest="$(fetch -o /dev/null -w '%{url_effective}' "$releases/latest")" || fail "could not find the latest release"
		version="${latest##*/}"
	fi
	version="${version#v}"
	case "$version" in
	[0-9]*.[0-9]*.[0-9]*) ;;
	*) fail "\"$version\" is not a version" ;;
	esac
	case "$version" in
	*[!0-9A-Za-z.-]*) fail "\"$version\" is not a version" ;;
	esac

	dir="${COT_CLI_DIR:-$HOME/.local/bin}"
	temp="$(mktemp -d)"
	new=""
	trap 'rm -rf "$temp"; [ -z "$new" ] || rm -f "$new"' EXIT
	trap 'exit 1' HUP INT TERM

	archive="cot-cli_${version}_${os}_${arch}.tar.gz"
	echo "Downloading cot-cli $version for $os $arch"
	fetch -o "$temp/$archive" "$releases/download/v$version/$archive" || fail "could not download $archive"
	fetch -o "$temp/checksums.txt" "$releases/download/v$version/checksums.txt" || fail "could not download the checksums"

	want="$(awk -v name="$archive" '$2 == name { print $1 }' "$temp/checksums.txt")"
	[ -n "$want" ] || fail "there is no checksum for $archive"
	[ "$(sha256 "$temp/$archive")" = "$want" ] || fail "the download does not match its checksum"

	tar -xzf "$temp/$archive" -C "$temp" cot || fail "could not unpack $archive"
	mkdir -p "$dir" || fail "could not create $dir"
	# Moving it into place replaces an older version in one step.
	new="$dir/.cot-cli.$$"
	cp "$temp/cot" "$new" || fail "could not write to $dir"
	chmod 755 "$new"
	mv -f "$new" "$dir/cot-cli" || fail "could not write to $dir"
	new=""

	# Another program called cot, such as the full app's, is left alone.
	if [ ! -e "$dir/cot" ] && [ ! -L "$dir/cot" ]; then
		ln -s cot-cli "$dir/cot"
	fi

	run=cot-cli
	if [ "$(readlink "$dir/cot" 2>/dev/null)" = cot-cli ]; then
		run=cot
	fi
	echo "Installed $dir/$run"
	case ":$PATH:" in
	*":$dir:"*)
		if [ "$run" = cot ] && [ "$(command -v cot)" != "$dir/cot" ]; then
			echo "You have another cot: $(command -v cot)"
			run=cot-cli
		fi
		echo "Run: $run"
		;;
	*) echo "$dir is not on your PATH. Add it, or run: $dir/$run" ;;
	esac
}

main
