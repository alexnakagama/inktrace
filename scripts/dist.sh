#!/usr/bin/env bash
# Writes the release archives and their checksums to dist/.
set -euo pipefail

cd "$(dirname "$0")/.."

stage=$(mktemp -d)
trap 'rm -rf "$stage"' EXIT

rm -rf dist
mkdir dist

build() {
	local os=$1 arch=$2
	local dir=$stage/${os}_$arch
	local modules path src file found
	local contents=(inktrace LICENSE third_party)

	mkdir -p "$dir/third_party"
	CGO_ENABLED=0 GOOS=$os GOARCH=$arch \
		go build -trimpath -ldflags='-s -w' -o "$dir/inktrace" ./cmd/inktrace
	cp LICENSE "$dir/"
	if [ -f README.md ]; then
		cp README.md "$dir/"
		contents+=(README.md)
	fi

	# The modules linked into this target, one "path<TAB>folder" per line.
	modules=$(CGO_ENABLED=0 GOOS=$os GOARCH=$arch go list -deps \
		-f '{{with .Module}}{{if not .Main}}{{.Path}}{{"\t"}}{{.Dir}}{{end}}{{end}}' \
		./cmd/inktrace | sort -u)
	while IFS=$'\t' read -r path src; do
		[ -n "$path" ] || continue
		found=
		for file in "$src"/LICENSE* "$src"/COPYING* "$src"/NOTICE*; do
			[ -f "$file" ] || continue
			mkdir -p "$dir/third_party/$path"
			cp "$file" "$dir/third_party/$path/"
			found=1
		done
		if [ -z "$found" ]; then
			echo "dist: no license file in module $path" >&2
			return 1
		fi
	done <<<"$modules"

	tar -czf "dist/inktrace_${os}_$arch.tar.gz" -C "$dir" "${contents[@]}"
}

pids=()
for os in linux darwin; do
	for arch in amd64 arm64; do
		build "$os" "$arch" &
		pids+=($!)
	done
done

# Wait for every build, so none is still writing when the script exits.
status=0
for pid in "${pids[@]}"; do
	wait "$pid" || status=1
done
[ "$status" -eq 0 ] || exit "$status"

cd dist
if command -v sha256sum >/dev/null; then
	sha256sum -- *.tar.gz >checksums.txt
else
	shasum -a 256 -- *.tar.gz >checksums.txt
fi
