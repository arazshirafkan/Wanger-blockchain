#!/bin/sh
# Upgrade the running Docker devnet through a governance vote, the way operators
# would: vote, wait for the halt, back up, replace the image, check the state.
# docs/operations/UPGRADE_RUNBOOK.md explains the steps. The faults (early start,
# defective release, skipped plan) are rehearsed by "make test-upgrade".
set -eu
cd "$(dirname "$0")/.."
export COMPOSE_PROGRESS=quiet COMPOSE_IGNORE_ORPHANS=true
NEXT=${NEXT:-wanger/wangerd:rehearsal-v2}
PLAN=rehearsal-v2
compose() { docker compose "$@"; }
cli() { ./wangerd.sh "$@" 2>/dev/null; }
fail() { echo "FAILED: $*" >&2; exit 1; }
field() { tr -d ' \n' | sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p" | head -n 1; }
rpc() { curl -fsS "http://127.0.0.1:$1/$2"; }
info() { rpc "$1" abci_info | field "$2"; }
operator() { # operator <n> <command...>: run wangerd as the operator of node n, with the keys of that node
  n=$1; shift
  docker run --rm --volumes-from "$(compose ps -q "node$n")" --network wanger-devnet_chain wanger/wangerd-tools:devnet \
    wangerd "$@" --from "operator$n" --home /node --keyring-backend test --node "tcp://node$n:26657" \
    --chain-id wanger-local-1 --fees 5000uwang --yes -o json 2>/dev/null
}

docker image inspect "$NEXT" >/dev/null 2>&1 || fail "no image $NEXT: use make devnet-upgrade"
[ -z "$(cli query upgrade applied $PLAN 2>/dev/null | grep -i height || true)" ] || fail "this devnet is already upgraded: make devnet-reset"

echo "1. The operators vote for the plan"
now=$(info 26657 last_block_height)
height=$((now + 55)) # 60 s of voting and a margin, at 2 s for each block
gov=$(cli query auth module-account gov -o json | tr -d ' \n' | grep -oE 'wanger1[0-9a-z]+' | head -n 1)
hash=$(compose run --rm -T --entrypoint sh cli -c "cat > /tmp/plan.json <<J
{\"title\":\"Rehearsal\",\"summary\":\"Upgrade rehearsal\",\"metadata\":\"\",\"deposit\":\"10000000uwang\",\"messages\":[{
\"@type\":\"/cosmos.upgrade.v1beta1.MsgSoftwareUpgrade\",\"authority\":\"$gov\",\"plan\":{\"name\":\"$PLAN\",\"height\":\"$height\",\"info\":\"\"}}]}
J
wangerd tx gov submit-proposal /tmp/plan.json --from alice --fees 7500uwang --gas 300000 --yes -o json --home /network/accounts" 2>/dev/null | field txhash)
cli query wait-tx "$hash" --timeout 20s >/dev/null || fail "the proposal is not in a block"
id=$(cli query gov proposals -o json | tr -d ' \n' | grep -oE '"id":"[0-9]+"' | tail -n 1 | grep -oE '[0-9]+')
for n in 0 1 2 3; do operator $n tx gov vote "$id" yes | grep -q '"code":0' || fail "vote of operator$n"; done
echo "   proposal $id, upgrade at height $height"

echo "2. All nodes stop before that height"
tries=0
for port in 26657 26667 26677 26687; do
  until [ "$(info $port last_block_height)" = $((height - 1)) ]; do
    tries=$((tries + 1)); [ $tries -le 240 ] || fail "port $port is at height $(info $port last_block_height)"; sleep 1
  done
done
cli query upgrade plan -o json | grep -q $PLAN || fail "the vote did not pass"
sleep 5
want=$(info 26657 last_block_app_hash)
for port in 26657 26667 26677 26687; do
  [ "$(info $port last_block_height) $(info $port last_block_app_hash)" = "$((height - 1)) $want" ] || fail "port $port differs"
done
for n in 0 1 2 3; do compose logs "node$n" 2>&1 | grep -q "UPGRADE \"$PLAN\" NEEDED at height: $height" || fail "node$n did not ask for the upgrade"; done
bob=$(cli keys show bob -a); before=$(cli query bank balance "$bob" uwang -o json | field amount)
echo "   height $((height - 1)), state $want on all nodes"

echo "3. Back up a node, then start the new release"
compose stop node0 node1 node2 node3
backup=$(mktemp)
docker run --rm --volumes-from "$(compose ps -aq node0)" wanger/wangerd-tools:devnet tar -c -C /node data > "$backup" || fail "backup"
tar -tf "$backup" | grep -q '^data/application.db/' || fail "the backup has no state"
echo "   backup of the stopped node0: $backup"
started=$(date +%s)
WANGERD_IMAGE=$NEXT compose up -d --no-deps --wait node0 node1 node2 node3
tries=0
until [ "$(info 26657 last_block_height 2>/dev/null || echo 0)" -ge $((height + 2)) ]; do
  tries=$((tries + 1)); [ $tries -le 60 ] || fail "no blocks after the upgrade"; sleep 1
done
finished=$(date +%s)
echo "   blocks again $((finished - started)) s after the start"

echo "4. Check the state"
decoded=$(rpc 26657 'abci_query?path="/store/rehearsal/key"&data=0x737570706c79' | field value | base64 -d)
[ -n "$decoded" ] || fail "the migration did not run"
[ "$(cli query bank total-supply-of uwang -o json | field amount)uwang" = "$decoded" ] || fail "the supply changed"
[ "$(cli query bank balance "$bob" uwang -o json | field amount)" = "$before" ] || fail "the balance of bob changed"
after=$(rpc 26657 "header?height=$((height + 1))" | field app_hash) # the header after the migration has its result
[ -n "$after" ] || fail "no state after the upgrade"
for port in 26667 26677 26687; do
  [ "$(rpc $port "header?height=$((height + 1))" | field app_hash)" = "$after" ] || fail "port $port has another state"
done
WANGERD_IMAGE=$NEXT scripts/verify.sh
echo "ok: the devnet runs $NEXT. Start it again with WANGERD_IMAGE=$NEXT, or go back with make devnet-reset"
