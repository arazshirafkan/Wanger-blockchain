#!/bin/bash
# Make the whole package of a release candidate from a commit, and check it. Publishes nothing, makes no tag.
# Usage: scripts/release_candidate.sh <commit> <version, such as v0.1.0-rc.1> [directory]
# Needs Go, Node, git, and the Python environment of the SDK ("make sdk-tools").
set -euo pipefail
ref=$1 version=$2
top=$(git rev-parse --show-toplevel)
out=$(realpath -m "${3:-dist-$version}")
[[ $version =~ ^v[0-9]+\.[0-9]+\.[0-9]+-rc\.[0-9]+$ ]] || { echo "not a version of a candidate: $version" >&2; exit 1; }
[ ! -e "$out" ] || { echo "$out exists already" >&2; exit 1; }
commit=$(git -C "$top" rev-parse --verify "$ref^{commit}")
SOURCE_DATE_EPOCH=$(git -C "$top" show -s --format=%ct "$commit")
export SOURCE_DATE_EPOCH
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
pack() { tar --sort=name --owner=0 --group=0 --numeric-owner --mtime="@$SOURCE_DATE_EPOCH" --mode=u+rwX,go+rX,go-w -C "$1" -cf - "${@:2}" | gzip -9n; }
mkdir -p "$out"

# 1. Programs: built twice, byte for byte equal, or the script ends.
RELEASE_VERSION=$version "$top/scripts/release.sh" "$commit" "$out/programs"

# 2. Pages and packages: twice too, in two directories.
for copy in one two; do
  mkdir -p "$work/$copy"
  git -C "$top" archive "$commit" | tar -x -C "$work/$copy"
  (
    cd "$work/$copy"
    npm ci --ignore-scripts --no-audit --no-fund > npm.log 2>&1 || { tail -20 npm.log >&2; exit 1; }
    npm run build -w @wanger/sdk && npm run build -w @wanger/explorer && npm run build -w @wanger/wallet
    npm pack -w @wanger/sdk --pack-destination .
    "$top/sdk/python/.venv/bin/python" -m build --wheel --no-isolation --outdir . sdk/python
  ) > "$work/$copy.log" 2>&1 || { tail -30 "$work/$copy.log" >&2; exit 1; }
  for page in explorer wallet; do pack "$work/$copy/$page" dist > "$work/$copy/$page.tar.gz"; done
done
mkdir "$out/pages" "$out/sdk"
for file in "$work"/one/{explorer,wallet}.tar.gz "$work"/one/*.tgz "$work"/one/*.whl; do
  cmp "$file" "$work/two/$(basename "$file")" || { echo "FAILED: $(basename "$file") is not reproducible" >&2; exit 1; }
  case $file in *.tar.gz) cp "$file" "$out/pages/" ;; *) cp "$file" "$out/sdk/" ;; esac
done
(cd "$work/one" && pack . sdk/go) > "$out/sdk/wanger-sdk-go.tar.gz"

# 3. What operators need besides the programs: installation, sentries, proxy, monitoring, documents, messages.
(cd "$work/one" && pack . deploy monitoring docs scripts chain/proto README.md SECURITY.md CHANGELOG.md CONTRIBUTING.md THIRD_PARTY_NOTICES.md) > "$out/operator-kit.tar.gz"

# 4. The parameters of the public testnet, as the program itself writes them, and a proof that a genesis for it can be built.
case $(uname -m) in x86_64) arch=amd64 ;; aarch64) arch=arm64 ;; *) echo "cannot run the programs here" >&2; exit 1 ;; esac
wangerd="$out/programs/wangerd-linux-$arch"
[ "$("$wangerd" version 2>&1)" = "$version" ] || { echo "FAILED: the program does not know its version" >&2; exit 1; }
"$top/scripts/check_candidate.sh" "$wangerd" "$work" > "$out/GENESIS_CHECK.txt" || { cat "$out/GENESIS_CHECK.txt" >&2; exit 1; }
cp "$work/network-parameters.json" "$out/"

# 5. Nothing secret, and nothing from a run.
mkdir "$work/look"
for file in "$out"/pages/*.gz "$out"/sdk/*.gz "$out"/sdk/*.tgz "$out/operator-kit.tar.gz"; do tar -xzf "$file" -C "$work/look"; done
if grep -rIlE -e '-----BEGIN [A-Z ]*PRIVATE KEY' -e '"priv_key": *\{' "$work/look" || find "$work/look" -name '*.db' -o -name 'priv_validator*.json' -o -name 'node_key.json' -o -name '.env' | grep .; then
  echo "FAILED: these files do not belong into a release" >&2; exit 1
fi

printf '{\n "version": "%s",\n "commit": "%s",\n "commit_time": %s,\n "go": "%s",\n "node": "%s",\n "npm": "%s",\n "python": "%s",\n "command": "scripts/release_candidate.sh %s %s",\n "published": false\n}\n' \
  "$version" "$commit" "$SOURCE_DATE_EPOCH" "$(go env GOVERSION)" "$(node --version)" "$(npm --version)" "$("$top/sdk/python/.venv/bin/python" -V | cut -d' ' -f2)" "$commit" "$version" > "$out/PROVENANCE.json"
(cd "$out" && find . -type f ! -name SHA256SUMS -printf '%P\n' | LC_ALL=C sort | xargs sha256sum) > "$work/sums"
mv "$work/sums" "$out/SHA256SUMS" && chmod 644 "$out/SHA256SUMS"
echo "ok: $version from $commit in $out. Nothing was published."
cat "$out/SHA256SUMS"
