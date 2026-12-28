#!/bin/sh
# Installs or updates lazyunity on macOS and Linux:
#   curl -fsSL https://lazyunity.dev/install.sh | sh
#
# Takes the latest GitHub release, verifies its SHA-256 and puts the binary into
# ~/.local/bin. Set LAZYUNITY_INSTALL_DIR to use another folder.
set -eu

releases=https://github.com/ManeFunction/lazyunity/releases

fail() {
	echo "lazyunity: $*" >&2
	exit 1
}

fetch() { # url file
	curl -fsSL --proto '=https' --retry 3 -o "$2" "$1" || fail "cannot download $1"
}

sha256() {
	if command -v sha256sum >/dev/null 2>&1; then
		sha256sum "$1"
	elif command -v shasum >/dev/null 2>&1; then
		shasum -a 256 "$1"
	else
		fail "sha256sum or shasum is needed to verify the download"
	fi
}

# Everything runs from main, called on the last line, so a script cut off in the
# middle of the download does nothing.
main() {
	case $(uname -s) in
	Darwin) os=darwin ;;
	Linux) os=linux ;;
	*) fail "$(uname -s) is not supported by this script, see $releases" ;;
	esac

	case $(uname -m) in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "there is no build for $(uname -m)" ;;
	esac
	# a shell under Rosetta reports x86_64 on Apple Silicon
	if [ "$os" = darwin ] && [ "$(sysctl -n sysctl.proc_translated 2>/dev/null || true)" = 1 ]; then
		arch=arm64
	fi

	dir=${LAZYUNITY_INSTALL_DIR:-$HOME/.local/bin}
	tmp=$(mktemp -d)
	new=
	trap 'rm -rf "$tmp"; [ -z "$new" ] || rm -f "$new"' EXIT
	trap 'exit 1' HUP INT TERM

	# checksums.txt also names the archives, so the version comes from it
	fetch "$releases/latest/download/checksums.txt" "$tmp/checksums.txt"
	line=$(grep "_${os}_${arch}\.tar\.gz\$" "$tmp/checksums.txt") || fail "the latest release has no build for $os $arch"
	want=${line%% *}
	archive=${line##* }
	version=${archive#lazyunity_}
	version=${version%"_${os}_${arch}.tar.gz"}

	echo "Installing lazyunity $version ($os $arch) into $dir"
	fetch "$releases/download/v$version/$archive" "$tmp/$archive"
	got=$(sha256 "$tmp/$archive")
	[ "${got%% *}" = "$want" ] || fail "the checksum of $archive does not match, nothing was installed"

	tar -xzf "$tmp/$archive" -C "$tmp" lazyunity
	mkdir -p "$dir"
	# copied next to the target, then renamed over it: safe even while lazyunity runs
	new=$dir/.lazyunity.$$
	cp "$tmp/lazyunity" "$new"
	chmod 755 "$new"
	mv -f "$new" "$dir/lazyunity"
	new=

	"$dir/lazyunity" --version

	found=$(command -v lazyunity || true)
	if [ -z "$found" ]; then
		echo "$dir is not on your PATH. Add this line to your shell profile:"
		echo "  export PATH=\"$dir:\$PATH\""
	elif [ "$found" != "$dir/lazyunity" ]; then
		echo "Another lazyunity comes first on your PATH: $found"
	fi
}

main
