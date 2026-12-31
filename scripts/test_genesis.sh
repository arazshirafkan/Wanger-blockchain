#!/bin/sh
# The whole ceremony for a genesis file with the real program: two operators, two independent builds, a signed manifest, changed
# files, and a network that starts from the result. All keys are made here and deleted at the end.
# Usage: scripts/test_genesis.sh <wangerd>
set -eu
W=$(realpath "$1")
T=$(mktemp -d)
pids=
cleanup() { [ -z "$pids" ] || kill $pids 2>/dev/null || true; wait; rm -rf "$T"; }
trap cleanup EXIT
fail() { echo "FAILED: $*" >&2; exit 1; }
CHAIN=wanger-local-1
START=2026-01-01T00:00:00Z
mkdir "$T/gentxs"
echo "address,uwang,purpose" > "$T/accounts.csv"

# Every operator: keys at home, and a genesis transaction signed for the coming network. Only public files leave the home.
for i in 0 1; do
  h="$T/op$i"
  "$W" init "op$i" --chain-id $CHAIN --home "$h" > /dev/null 2>&1
  "$W" keys add operator --keyring-backend test --home "$h" > /dev/null 2>&1
  a=$("$W" keys show operator -a --keyring-backend test --home "$h")
  "$W" genesis apply-network local --home "$h" > /dev/null
  "$W" genesis add-genesis-account "$a" 20000000uwang --home "$h"
  "$W" genesis gentx operator 10000000uwang --chain-id $CHAIN --moniker "op$i" --keyring-backend test --home "$h" --output-document "$T/gentxs/op$i.json" > /dev/null 2>&1
  echo "$a,20000000,validator $i" >> "$T/accounts.csv"
done

# Two people build the file, the second one with the lists in another order.
"$W" genesis build local --accounts "$T/accounts.csv" --gentxs "$T/gentxs" --time $START --output "$T/one.json" > /dev/null
mkdir "$T/other"
cp "$T/gentxs/op0.json" "$T/other/z.json"; cp "$T/gentxs/op1.json" "$T/other/a.json"
{ sed -n 1p "$T/accounts.csv"; sed -n 3p "$T/accounts.csv"; sed -n 2p "$T/accounts.csv"; } > "$T/accounts2.csv"
"$W" genesis build local --accounts "$T/accounts2.csv" --gentxs "$T/other" --time 2026-01-01T03:30:00+03:30 --output "$T/two.json" --home "$T/op1" > /dev/null
cmp "$T/one.json" "$T/two.json" || fail "two builds differ"
cmp "$T/one.json.manifest.json" "$T/two.json.manifest.json" || fail "two manifests differ"
echo "ok: two independent builds give the same bytes"

# The coordinator signs the manifest; everybody checks the signature, then the file.
openssl genpkey -algorithm ed25519 -out "$T/coordinator.pem" 2> /dev/null
openssl pkey -in "$T/coordinator.pem" -pubout -out "$T/coordinator.pub"
m="$T/one.json.manifest.json"
openssl pkeyutl -sign -rawin -inkey "$T/coordinator.pem" -in "$m" -out "$m.sig"
signed() { openssl pkeyutl -verify -rawin -pubin -inkey "$T/coordinator.pub" -in "$1" -sigfile "$m.sig" > /dev/null 2>&1; }
signed "$m" || fail "a good signature is refused"
"$W" genesis verify "$T/one.json" "$m"

sed 's/"accounts": 2/"accounts": 3/' "$m" > "$T/changed.manifest.json"
cmp -s "$m" "$T/changed.manifest.json" && fail "the test did not change the manifest"
signed "$T/changed.manifest.json" && fail "a changed manifest keeps its signature"
"$W" genesis verify "$T/one.json" "$T/changed.manifest.json" 2> /dev/null && fail "a wrong manifest is accepted"
sed 's/2026-01-01T00:00:00Z/2026-01-01T00:00:01Z/' "$T/one.json" > "$T/changed.json"
"$W" genesis verify "$T/changed.json" "$m" 2> /dev/null && fail "a changed genesis is accepted"
echo "ok: a changed genesis and a changed manifest are refused"

# The network starts from the file. It needs both validators, so blocks prove that both accepted it.
peer="$("$W" comet show-node-id --home "$T/op0")@127.0.0.1:36656"
for i in 0 1; do
  cp "$T/one.json" "$T/op$i/config/genesis.json"
  "$W" start --home "$T/op$i" --p2p.laddr "tcp://127.0.0.1:3665$((6 + i))" --rpc.laddr "tcp://127.0.0.1:3675$((6 + i))" --p2p.persistent_peers "$([ $i = 1 ] && echo "$peer" || true)" \
    --grpc.enable=false --api.enable=false --minimum-gas-prices 0.025uwang --rpc.pprof_laddr "" > "$T/op$i.log" 2>&1 &
  pids="$pids $!"
done
block() { curl -fs "http://127.0.0.1:3675$1/block?height=3" 2> /dev/null | sed -n 's/.*"app_hash":"\([0-9A-F]*\)".*/\1/p'; }
n=0
until [ -n "$(block 6)" ] && [ -n "$(block 7)" ]; do
  n=$((n + 1)); [ $n -lt 60 ] || { tail -n 20 "$T/op0.log"; fail "no third block"; }
  sleep 1
done
[ "$(block 6)" = "$(block 7)" ] || fail "the two nodes have different states"
echo "ok: a network of both operators starts from the file, and both have the same state at block 3"
