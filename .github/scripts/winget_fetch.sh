#!/usr/bin/env bash
# Download the WinGet manifests for one version from the lazyunity-<version> branch of
# ManeFunction/winget-pkgs (the branch GoReleaser opens the microsoft/winget-pkgs PR from)
# into $MANIFEST_DIR. The version is $INPUT_VERSION, or the one in cmd/lazyunity/main.go.
set -euo pipefail

version="${INPUT_VERSION:-}"
if [ -z "$version" ]; then
  version="$(sed -n 's/^var version = "\([^"]*\)".*/\1/p' cmd/lazyunity/main.go)"
fi
if ! [[ "$version" =~ ^[0-9A-Za-z.+-]+$ ]]; then
  echo "bad version: '$version'" >&2
  exit 1
fi

repo="ManeFunction/winget-pkgs"
ref="lazyunity-$version"
path="manifests/m/ManeFunction/lazyunity/$version"
echo "Fetching $repo@$ref:$path"

mkdir -p "$MANIFEST_DIR"
for name in $(gh api "repos/$repo/contents/$path?ref=$ref" --jq '.[].name'); do
  gh api "repos/$repo/contents/$path/$name?ref=$ref" -H "Accept: application/vnd.github.raw" > "$MANIFEST_DIR/$name"
  echo "  $name"
done
