#!/bin/sh
# Build the files of a release from a commit, twice, and compare. Publishes nothing. Usage: scripts/release.sh <commit or tag> [directory]
# RELEASE_VERSION names a build that has no tag yet. With SIGN_KEY=<ed25519 key in PEM> it also signs the checksums. Everybody can repeat this and compare SHA256SUMS.
set -eu
ref=$1
out=$(realpath -m "${2:-dist}")
top=$(git rev-parse --show-toplevel)
commit=$(git -C "$top" rev-parse --verify "$ref^{commit}")
version=${RELEASE_VERSION:-$(git -C "$top" describe --tags --exact-match "$commit" 2> /dev/null || git -C "$top" rev-parse --short=12 "$commit")}
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
[ ! -e "$out" ] || { echo "$out exists already" >&2; exit 1; }
mkdir -p "$out" "$work/one" "$work/another-place/two"

# Only committed files, in two different directories, the second time without any cache.
for copy in one another-place/two; do
  git -C "$top" archive "$commit" | tar -x -C "$work/$copy"
  for arch in ${ARCHS:-amd64 arm64}; do
    [ $copy = one ] || export GOCACHE="$work/cache-$arch"
    for module in "chain ./cmd/wangerd ./cmd/wanger-signer" "gateway ./cmd/wanger-gateway ./cmd/wanger-faucet"; do
      set -- $module
      dir=$1; shift
      mkdir -p "$work/$copy/dist-$arch"
      (cd "$work/$copy/$dir" && CGO_ENABLED=0 GOOS=linux GOARCH=$arch go build -mod=readonly -trimpath -buildvcs=false -o "$work/$copy/dist-$arch/" \
        -ldflags "-s -w -buildid= -X github.com/cosmos/cosmos-sdk/version.Name=wanger -X github.com/cosmos/cosmos-sdk/version.AppName=wangerd \
        -X github.com/cosmos/cosmos-sdk/version.Version=$version -X github.com/cosmos/cosmos-sdk/version.Commit=$commit" "$@")
    done
    rm -rf "$work/cache-$arch"
  done
done
for arch in ${ARCHS:-amd64 arm64}; do
  for file in "$work/one/dist-$arch"/*; do
    name=$(basename "$file")
    cmp "$file" "$work/another-place/two/dist-$arch/$name" || { echo "FAILED: $name for $arch is not reproducible" >&2; exit 1; }
    cp "$file" "$out/$name-linux-$arch"
  done
done
# What went into it: Go version and every module with its checksum.
go version -m "$out"/*-linux-* | sed "s#$out/##" > "$out/MODULES.txt"
# The notes are the part of the changelog for this version, or the part that is not released yet.
awk -v v="${version#v}" '/^## /{on = ($2 == v || $2 == "v" v || (!hit && $2 == "Unreleased")); if ($2 == v) hit = 1} on' "$work/one/CHANGELOG.md" > "$out/NOTES.md"
[ -s "$out/NOTES.md" ] || { echo "FAILED: the changelog has nothing about $version" >&2; exit 1; }
printf '{"version":"%s","commit":"%s","go":"%s","builder":"scripts/release.sh"}\n' "$version" "$commit" "$(go env GOVERSION)" > "$out/BUILD.json"
(cd "$out" && sha256sum -- * > "$work/sums" && mv "$work/sums" SHA256SUMS && chmod 644 SHA256SUMS)
if [ -n "${SIGN_KEY:-}" ]; then openssl pkeyutl -sign -rawin -inkey "$SIGN_KEY" -in "$out/SHA256SUMS" -out "$out/SHA256SUMS.sig"; fi
echo "ok: built twice with the same result:"
cat "$out/SHA256SUMS"
