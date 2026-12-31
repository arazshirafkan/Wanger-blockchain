#!/bin/sh
# Fill the disk of a validator while it makes blocks, free it again, and check that nothing is lost or signed twice.
# Runs in one container with a small disk in memory. Usage: scripts/test_disk_full.sh [image]
set -eu
exec docker run --rm --network none --cap-drop ALL --tmpfs /small:size=64m,mode=1777 --entrypoint sh "${1:-wanger/wangerd-tools:devnet}" -euc '
  H=/small/node
  fail() { echo "FAILED: $*"; tail -n 25 /tmp/log; exit 1; }
  height() { wangerd status --home $H 2> /dev/null | sed -n "s/.*\"latest_block_height\":\"\([0-9]*\)\".*/\1/p"; }
  wait_height() { n=0; until [ "$(height || true)" -ge "$1" ] 2> /dev/null; do n=$((n+1)); [ $n -lt 60 ] || fail "no block $1"; sleep 1; done; }
  begin() { wangerd start --home $H --minimum-gas-prices 0.025uwang --grpc.enable=false --api.enable=false > /tmp/log 2>&1 & pid=$!; }
  { wangerd init one --chain-id wanger-local-1 --home $H
    wangerd keys add k --keyring-backend test --home $H
    wangerd genesis apply-network local --home $H
    wangerd genesis add-genesis-account "$(wangerd keys show k -a --keyring-backend test --home $H)" 20000000uwang --home $H
    wangerd genesis gentx k 10000000uwang --chain-id wanger-local-1 --keyring-backend test --home $H
    wangerd genesis collect-gentxs --home $H; } > /tmp/log 2>&1 || fail "setup"
  begin; wait_height 5
  dd if=/dev/zero of=/small/ballast bs=64k > /dev/null 2>&1 || true
  n=0; while kill -0 $pid 2> /dev/null && [ $n -lt 30 ]; do n=$((n+1)); sleep 1; done
  grep -q "no space left on device" /tmp/log || fail "the log does not name the reason"
  if kill -0 $pid 2> /dev/null; then
    a=$(height || true); sleep 4; [ "$a" = "$(height || true)" ] || fail "the node goes on without a disk"
    echo "ok: the node stops making blocks and names the reason; the process stays, so only the block height shows the problem"
    kill -9 $pid; wait $pid 2> /dev/null || true
  else
    echo "ok: the node ends and names the reason"
  fi
  signed=$(sed -n "s/.*\"height\": \"\([0-9]*\)\".*/\1/p" $H/data/priv_validator_state.json)
  [ -n "$signed" ] || fail "the memory of the last signature is lost"
  rm /small/ballast
  begin; wait_height $((signed + 5))
  grep -qiE "conflicting data|double" /tmp/log && fail "the validator signed twice"
  echo "ok: with free space it goes on from height $signed"
'
