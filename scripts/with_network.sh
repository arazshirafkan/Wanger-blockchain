#!/bin/sh
# Run a command while a fresh four-validator test network runs on this computer. Usage: scripts/with_network.sh <command...>
# The command finds the network in WANGER_CHAIN_ID, WANGER_RPC, WANGER_GRPC, WANGER_REST, WANGER_HOME (accounts and their
# recovery phrases) and WANGER_DIR (node homes and logs). The network and its files are gone afterwards; KEEP=1 keeps the files.
set -eu
root=$(cd "$(dirname "$0")/.." && pwd)
WANGERD=${WANGERD:-$root/build/wangerd}
BASE_PORT=${BASE_PORT:-26000}
NETWORK=${NETWORK:-integration}
dir=$(mktemp -d)
pids=
cleanup() {
  trap - EXIT INT TERM
  for pid in $pids; do kill "$pid" 2>/dev/null && kill -CONT "$pid" 2>/dev/null || true; done
  wait
  [ -n "${KEEP:-}" ] && echo "files: $dir" >&2 || rm -rf "$dir"
}
trap cleanup EXIT
trap 'exit 130' INT TERM

WANGERD=$WANGERD NETWORK=$NETWORK LAYOUT=native OUT=$dir BASE_PORT=$BASE_PORT sh "$root/devnet/scripts/init.sh" >&2
for i in 0 1 2 3; do
  "$WANGERD" start --home "$dir/node$i" > "$dir/node$i.log" 2>&1 &
  pids="$pids $!"
done
export WANGERD WANGER_METRICS_PORT=$((BASE_PORT + 400))
export WANGER_CHAIN_ID=wanger-$NETWORK-1 WANGER_DIR=$dir WANGER_HOME=$dir/accounts
export WANGER_RPC=http://127.0.0.1:$BASE_PORT WANGER_GRPC=127.0.0.1:$((BASE_PORT + 200)) WANGER_REST=http://127.0.0.1:$((BASE_PORT + 300))
tries=0
until curl -sf "$WANGER_REST/cosmos/base/tendermint/v1beta1/blocks/3" > /dev/null; do
  tries=$((tries + 1))
  if [ $tries -gt 120 ]; then echo "the network did not start" >&2; tail -n 20 "$dir"/node*.log >&2; exit 1; fi
  sleep 0.5
done
"$@"
