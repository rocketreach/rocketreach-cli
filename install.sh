#!/bin/sh
# Installs the rocketreach CLI on macOS or Linux:
#
#   curl -fsSL https://raw.githubusercontent.com/rocketreach/rocketreach-cli/main/install.sh | sh
#
# It downloads the archive for this machine from the latest GitHub Release,
# checks it against the release's checksums.txt, and puts rocketreach in
# ~/.local/bin. No sudo needed.
#
#   ROCKETREACH_VERSION=1.2.3   install that version instead of the latest
#
# Everything runs inside main, which is called on the last line, so a download
# that's cut off partway runs nothing.
set -eu

main() {
	base="${ROCKETREACH_DOWNLOAD_URL:-https://github.com/rocketreach/rocketreach-cli/releases}"
	[ -n "${HOME:-}" ] || die "HOME isn't set, so there's nowhere to install to."
	# The platform first, so Windows and other unsupported systems hear about
	# that instead of a missing tool.
	detect_platform
	need curl
	need tar
	command -v sha256sum >/dev/null 2>&1 || command -v shasum >/dev/null 2>&1 ||
		die "sha256sum or shasum is needed to check the download, but neither is installed."

	if [ -n "${ROCKETREACH_VERSION:-}" ]; then
		version="${ROCKETREACH_VERSION#v}"
		is_version "$version" || die "ROCKETREACH_VERSION=$ROCKETREACH_VERSION isn't a version. Use one like 1.2.3."
		checksums_url="$base/download/v$version/checksums.txt"
	else
		version=""
		checksums_url="$base/latest/download/checksums.txt"
	fi

	bin_dir="$HOME/.local/bin"
	# The new binary is copied here first, then renamed over the old one, so
	# nothing ever sees a half-written rocketreach. It's outside $tmp, so a run
	# that stops before the rename removes it separately.
	staged="$bin_dir/.rocketreach.$$"
	tmp="$(mktemp -d "${TMPDIR:-/tmp}/rocketreach.XXXXXX")"
	trap 'rm -rf "$tmp"; rm -f "$staged"' EXIT
	trap 'exit 1' HUP INT TERM

	if ! download "$checksums_url" "$tmp/checksums.txt"; then
		if [ -n "$version" ]; then
			die "couldn't download v$version's checksums.txt. Is $version a released version? See $base."
		fi
		die "couldn't download the latest release's checksums.txt from $base."
	fi
	find_archive
	echo "Downloading rocketreach v$version for $os/$arch"
	download "$base/download/v$version/$archive" "$tmp/$archive" || die "couldn't download $archive."
	verify

	tar -xzf "$tmp/$archive" -C "$tmp" rocketreach
	mkdir -p "$bin_dir"
	cp "$tmp/rocketreach" "$staged"
	chmod 755 "$staged"
	mv -f "$staged" "$bin_dir/rocketreach"
	echo "Installed rocketreach v$version to $bin_dir/rocketreach"

	case ":${PATH:-}:" in
	*":$bin_dir:"*) ;;
	*)
		# shellcheck disable=SC2016 # printed for the user to copy, unexpanded
		path_line='export PATH="$HOME/.local/bin:$PATH"'
		printf '\n%s isn'"'"'t on your PATH. Add this line to your shell'"'"'s startup file (~/.zshrc, ~/.bashrc or ~/.profile):\n\n  %s\n\n' "$bin_dir" "$path_line"
		;;
	esac
}

die() {
	echo "rocketreach install: $*" >&2
	exit 1
}

need() {
	command -v "$1" >/dev/null 2>&1 || die "$1 is needed but isn't installed."
}

# Sets os and arch to GoReleaser's names for this machine.
detect_platform() {
	case "$(uname -s)" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	MINGW* | MSYS* | CYGWIN* | Windows_NT)
		die "this script is for macOS and Linux. On Windows, install with npm (npm install -g @rocketreach/cli) or download rocketreach.exe from $base."
		;;
	*) die "there's no rocketreach build for $(uname -s). See $base." ;;
	esac
	cpu="$(uname -m)"
	case "$cpu" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) die "there's no rocketreach build for $cpu CPUs, only x86_64 and arm64." ;;
	esac
	# A shell running under Rosetta reports x86_64 on an arm64 Mac. The arm64
	# build runs there natively.
	if [ "$os" = darwin ] && [ "$arch" = amd64 ] &&
		[ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
		arch=arm64
	fi
}

# 1.2.3, with an optional -prerelease or +build suffix. One line only.
is_version() {
	printf '%s' "$1" | awk '/^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]*)?$/ { ok = 1 } END { exit !(ok && NR == 1) }'
}

download() {
	curl --fail --silent --show-error --location --proto '=https,file' --proto-redir '=https' -o "$2" "$1"
}

# Sets archive and sum from checksums.txt, and version when it isn't pinned.
find_archive() {
	suffix="_${os}_${arch}.tar.gz"
	if [ -n "$version" ]; then
		match="$(awk -v name="rocketreach_$version$suffix" '$2 == name' "$tmp/checksums.txt")"
	else
		match="$(awk -v suffix="$suffix" 'index($2, "rocketreach_") == 1 && length($2) > length(suffix) && substr($2, length($2) - length(suffix) + 1) == suffix' "$tmp/checksums.txt")"
	fi
	[ -n "$match" ] || die "the release has no archive for $os/$arch."
	[ "$(printf '%s\n' "$match" | wc -l)" -eq 1 ] || die "the release lists more than one archive for $os/$arch."
	sum="${match%% *}"
	archive="${match##* }"
	if [ -z "$version" ]; then
		version="${archive#rocketreach_}"
		version="${version%"$suffix"}"
		is_version "$version" || die "the latest release's archive, $archive, doesn't have a version in its name."
	fi
}

verify() {
	if command -v sha256sum >/dev/null 2>&1; then
		actual="$(sha256sum "$tmp/$archive")"
	else
		actual="$(shasum -a 256 "$tmp/$archive")"
	fi
	actual="${actual%% *}"
	[ "$actual" = "$sum" ] || die "$archive doesn't match the release's checksums.txt, so it wasn't installed. Try again, and report it if it keeps happening."
}

main "$@"
