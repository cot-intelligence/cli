#!/bin/sh
# Installs cot-lite on macOS and Linux: downloads a release, checks it against
# the published checksums, and puts the program in a folder of your own.
#
#   COT_LITE_DIR      where to put it, ~/.local/bin by default
#   COT_LITE_VERSION  which version, the latest by default
set -eu

releases="https://github.com/cot-intelligence/cli/releases"

fail() {
	echo "cot-lite was not installed: $*" >&2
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

	version="${COT_LITE_VERSION:-}"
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

	dir="${COT_LITE_DIR:-$HOME/.local/bin}"
	temp="$(mktemp -d)"
	new=""
	trap 'rm -rf "$temp"; [ -z "$new" ] || rm -f "$new"' EXIT
	trap 'exit 1' HUP INT TERM

	archive="cot-lite_${version}_${os}_${arch}.tar.gz"
	echo "Downloading cot-lite $version for $os $arch"
	fetch -o "$temp/$archive" "$releases/download/v$version/$archive" || fail "could not download $archive"
	fetch -o "$temp/checksums.txt" "$releases/download/v$version/checksums.txt" || fail "could not download the checksums"

	want="$(awk -v name="$archive" '$2 == name { print $1 }' "$temp/checksums.txt")"
	[ -n "$want" ] || fail "there is no checksum for $archive"
	[ "$(sha256 "$temp/$archive")" = "$want" ] || fail "the download does not match its checksum"

	tar -xzf "$temp/$archive" -C "$temp" cot-lite || fail "could not unpack $archive"
	mkdir -p "$dir" || fail "could not create $dir"
	# Moving it into place replaces an older version in one step.
	new="$dir/.cot-lite.$$"
	cp "$temp/cot-lite" "$new" || fail "could not write to $dir"
	chmod 755 "$new"
	mv -f "$new" "$dir/cot-lite" || fail "could not write to $dir"
	new=""

	echo "Installed $dir/cot-lite"
	case ":$PATH:" in
	*":$dir:"*) echo "Run: cot-lite" ;;
	*) echo "$dir is not on your PATH. Add it, or run: $dir/cot-lite" ;;
	esac
}

main
