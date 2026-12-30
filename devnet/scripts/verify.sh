#!/bin/sh
# Check a running devnet from the outside: blocks, a transfer, agreement between
# the nodes, and a network split made with Docker.
set -eu
cd "$(dirname "$0")/.."
export COMPOSE_PROGRESS=quiet
compose() { docker compose "$@"; }
cli() { ./wangerd.sh "$@" 2>/dev/null; }
fail() { echo "FAILED: $*" >&2; exit 1; }
field() { sed -n "s/.*\"$1\":\"\([^\"]*\)\".*/\1/p" | head -n 1; }
status() { curl -fsS "http://127.0.0.1:$1/status" | tr -d ' \n'; }
height() { status "$1" | field latest_block_height; }
wait_height() { # wait_height <port> <height> <seconds>
  n=0
  until [ "$(height "$1" 2>/dev/null || echo 0)" -ge "$2" ] 2>/dev/null; do
    n=$((n + 1)); [ $n -le "$3" ] || fail "port $1 did not reach height $2"; sleep 1
  done
}
agree() {
  target=$(height 26657)
  want=
  for port in 26657 26667 26677 26687; do
    wait_height $port "$target" 40
    got=$(curl -fsS "http://127.0.0.1:$port/header?height=$target" | tr -d ' \n' | field app_hash)
    [ -n "$got" ] && [ "${want:-$got}" = "$got" ] || fail "different state at height $target"
    want=$got
  done
  echo "ok: 4 nodes have state $want at height $target"
}
balance() { cli query bank balance "$1" uwang -o json | tr -d ' ' | field amount; }

wait_height 26657 3 60
agree

bob=$(cli keys show bob -a)
before=$(balance "$bob")
hash=$(cli tx bank send alice "$bob" 1000uwang --fees 5000uwang -y -o json | field txhash)
cli query wait-tx "$hash" --timeout 20s >/dev/null || fail "transaction $hash is not in a block"
[ "$(balance "$bob")" -eq $((before + 1000)) ] || fail "bob did not receive the transfer"
echo "ok: transfer $hash"

node() { compose ps -q "$1"; }
cut() { docker network disconnect wanger-devnet_chain "$(node "$1")"; }
join() { docker network connect --alias "$1" --ip "172.30.26.1${1#node}" wanger-devnet_chain "$(node "$1")"; }
# A split keeps the addresses of the nodes, so they come back with the same one.
trap 'join node2 2>/dev/null || true; join node3 2>/dev/null || true' EXIT

cut node3
wait_height 26657 $(($(height 26657) + 3)) 40
echo "ok: 3 of 4 validators go on without the unreachable one"

cut node2
sleep 4
stopped=$(height 26657)
sleep 8
[ "$(height 26657)" = "$stopped" ] || fail "2 of 4 validators committed a block"
echo "ok: without two thirds of the power no block is committed (height $stopped)"

join node2
join node3
wait_height 26657 $((stopped + 2)) 90 # peers notice dead connections after up to a minute
echo "ok: the network goes on after the split"
agree
