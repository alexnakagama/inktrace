#!/bin/sh
# Installs the latest inktrace release on Linux or macOS, without Go.
# Settings, as environment variables:
#   INKTRACE_VERSION      a release tag such as v0.1.1 (default: the latest)
#   INKTRACE_INSTALL_DIR  where the binary goes (default: ~/.local/bin)
set -eu

fail() {
	echo "inktrace install: $*" >&2
	exit 1
}

# Everything runs from main, called on the last line, so that a download cut
# short by "curl | sh" runs nothing.
main() {
	case "$(uname -s)" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	*) fail "$(uname -s) is not supported, only Linux and macOS" ;;
	esac
	case "$(uname -m)" in
	x86_64 | amd64) arch=amd64 ;;
	aarch64 | arm64) arch=arm64 ;;
	*) fail "$(uname -m) is not supported, only amd64 and arm64" ;;
	esac

	command -v curl >/dev/null || fail "curl is needed"
	command -v tar >/dev/null || fail "tar is needed"
	if command -v sha256sum >/dev/null; then
		sha256="sha256sum"
	elif command -v shasum >/dev/null; then
		sha256="shasum -a 256"
	else
		fail "sha256sum or shasum is needed to check the download"
	fi

	dir=${INKTRACE_INSTALL_DIR:-${HOME:?}/.local/bin}
	releases=https://github.com/alexnakagama/inktrace/releases
	if [ -n "${INKTRACE_VERSION:-}" ]; then
		base=$releases/download/$INKTRACE_VERSION
	else
		base=$releases/latest/download
	fi
	archive=inktrace_${os}_${arch}.tar.gz

	tmp=$(mktemp -d)
	new=
	trap 'rm -rf "$tmp"; [ -z "$new" ] || rm -f "$new"' EXIT
	trap 'exit 1' HUP INT TERM

	echo "Downloading $archive"
	curl -fsSL -o "$tmp/$archive" "$base/$archive" || fail "could not download $base/$archive"
	curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" || fail "could not download $base/checksums.txt"

	want=$(awk -v name="$archive" '$2 == name { print $1 }' "$tmp/checksums.txt")
	got=$($sha256 <"$tmp/$archive" | awk '{ print $1 }')
	[ -n "$want" ] || fail "checksums.txt does not list $archive"
	[ "$got" = "$want" ] || fail "the checksum of $archive does not match, nothing was installed"

	tar -xzf "$tmp/$archive" -C "$tmp" inktrace
	mkdir -p "$dir"
	[ ! -d "$dir/inktrace" ] || fail "$dir/inktrace is a folder"
	# Copy, then rename, so that an inktrace in use is replaced safely.
	new=$dir/.inktrace.new.$$
	cp "$tmp/inktrace" "$new"
	chmod 755 "$new"
	version=$("$new" version) || fail "the downloaded binary does not run here, nothing was installed"
	mv -f "$new" "$dir/inktrace"
	new=

	echo "Installed $version to $dir/inktrace"
	case ":$PATH:" in
	*":$dir:"*)
		found=$(command -v inktrace || true)
		if [ "$found" != "$dir/inktrace" ]; then
			echo "Note: another inktrace comes first on your PATH: $found"
		fi
		;;
	*)
		echo "$dir is not on your PATH. Add this line to your shell's startup file"
		echo "(~/.zshrc for zsh, ~/.bashrc for bash), then open a new terminal:"
		echo "  export PATH=\"$dir:\$PATH\""
		;;
	esac
	echo "Next, connect your agents: inktrace setup claude, inktrace setup codex"
}

main
