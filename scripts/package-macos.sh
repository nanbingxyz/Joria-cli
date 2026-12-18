#!/bin/sh
set -eu

version=${1:-dev}
case "$version" in
    *[!a-zA-Z0-9._-]*) printf 'Invalid release version\n' >&2; exit 2 ;;
esac

cd "$(dirname "$0")/.."
project_dir=$(pwd)
release_dir="$project_dir/dist"
go_bin=${JORIA_CLI_GO:-go}
staging=$(mktemp -d "${TMPDIR:-/tmp}/joria-cli-release.XXXXXXXX")
trap 'rm -rf "$staging"' EXIT

mkdir -p "$release_dir"
for arch in arm64 amd64; do
    name="joria-$version-darwin-$arch"
    bundle="$staging/$name"
    mkdir "$bundle"
    CGO_ENABLED=0 GOOS=darwin GOARCH="$arch" "$go_bin" build -mod=readonly -trimpath -buildvcs=false \
        -ldflags="-s -w -macos=14.0 -X main.version=$version" -o "$bundle/joria" ./cmd/joria
    cp README.md README.zh-CN.md "$bundle/"
    tar -czf "$release_dir/$name.tar.gz" -C "$staging" "$name"
done

cd "$release_dir"
/usr/bin/shasum -a 256 "joria-$version-darwin-arm64.tar.gz" "joria-$version-darwin-amd64.tar.gz" > SHA256SUMS
