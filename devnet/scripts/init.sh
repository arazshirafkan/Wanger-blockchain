#!/bin/sh
# Create the files of a four-validator TEST network, with the same commands that
# independent operators would use: every node makes its own keys and signs its own
# genesis transaction, and all nodes get the same genesis file.
#
#   WANGERD   wangerd binary                 (default: wangerd)
#   NETWORK   local | integration            (default: local)
#   OUT       directory for the node homes   (default: ./data)
#   LAYOUT    docker: one host per node, standard ports
#             native: all nodes on 127.0.0.1, own ports (BASE_PORT and up)
#
# The account keys are stored without a passphrase ("test" keyring). They must
# never be used for anything but this network.
set -eu

WANGERD=${WANGERD:-wangerd}
NETWORK=${NETWORK:-local}
OUT=${OUT:-./data}
LAYOUT=${LAYOUT:-native}
BASE_PORT=${BASE_PORT:-27000}
NODES="0 1 2 3"

case $NETWORK in
  local) CHAIN_ID=wanger-local-1; BLOCK_TIME=2s ;;
  integration) CHAIN_ID=wanger-integration-1; BLOCK_TIME=500ms ;;
  *) echo "init.sh only creates test networks, not \"$NETWORK\"" >&2; exit 1 ;;
esac

if [ -f "$OUT/.complete" ]; then
  echo "network files already exist in $OUT"
  exit 0
fi

ACCOUNTS=$OUT/accounts # home of the people who use the network
home() { echo "$OUT/node$1"; }
host() { if [ "$LAYOUT" = docker ]; then echo "node$1"; else echo 127.0.0.1; fi; }
port() { # port <standard port> <native offset> <node>
  if [ "$LAYOUT" = docker ]; then echo "$1"; else echo $((BASE_PORT + $2 + $3)); fi
}
quiet() { # show the output of a command only when it fails
  if ! out=$("$@" 2>&1); then echo "failed: $*" >&2; echo "$out" >&2; exit 1; fi
}
setting() { "$WANGERD" config set "$2" "$3" "$4" --home "$1" --skip-validate; }
new_key() { quiet "$WANGERD" keys add "$1" --home "$2" --keyring-backend test --output json; }
address() { "$WANGERD" keys show "$1" -a --home "$2" --keyring-backend test; }
fund() { "$WANGERD" genesis add-genesis-account "$1" "$2" --home "$(home 0)"; }

for i in $NODES; do
  quiet "$WANGERD" init "node$i" --chain-id "$CHAIN_ID" --home "$(home "$i")"
  new_key "operator$i" "$(home "$i")"
done
mkdir -p "$ACCOUNTS"
# Recovery phrases of the two TEST accounts, for programs that sign without wangerd.
for name in alice bob; do
  "$WANGERD" keys add "$name" --home "$ACCOUNTS" --keyring-backend test --output json 2>/dev/null |
    sed -n 's/.*"mnemonic":"\([^"]*\)".*/\1/p' > "$ACCOUNTS/$name.mnemonic"
  chmod 600 "$ACCOUNTS/$name.mnemonic"
  [ -s "$ACCOUNTS/$name.mnemonic" ] || { echo "no recovery phrase for $name" >&2; exit 1; }
done

# Test-only allocations.
"$WANGERD" genesis apply-network "$NETWORK" --home "$(home 0)"
for i in $NODES; do fund "$(address "operator$i" "$(home "$i")")" 1000000000000uwang; done
fund "$(address alice "$ACCOUNTS")" 100000000000uwang
fund "$(address bob "$ACCOUNTS")" 100000000000uwang

# Each operator signs a genesis transaction that bonds half of its tokens.
mkdir -p "$(home 0)/config/gentx"
for i in $NODES; do
  [ "$i" = 0 ] || cp "$(home 0)/config/genesis.json" "$(home "$i")/config/genesis.json"
  quiet "$WANGERD" genesis gentx "operator$i" 500000000000uwang --chain-id "$CHAIN_ID" --moniker "node$i" \
    --commission-rate 0.05 --commission-max-rate 0.20 --commission-max-change-rate 0.01 \
    --ip "$(host "$i")" --home "$(home "$i")" --keyring-backend test \
    --output-document "$(home 0)/config/gentx/node$i.json"
done
quiet "$WANGERD" genesis collect-gentxs --home "$(home 0)"
"$WANGERD" genesis check-network "$NETWORK" --home "$(home 0)"

PEERS=
for i in $NODES; do
  id=$("$WANGERD" comet show-node-id --home "$(home "$i")")
  PEERS="$PEERS${PEERS:+,}$id@$(host "$i"):$(port 26656 100 "$i")"
done

configure() { # configure <node>
  i=$1
  h=$(home "$i")
  if [ "$LAYOUT" = docker ]; then bind=0.0.0.0; else bind=127.0.0.1; fi
  [ "$i" = 0 ] || cp "$(home 0)/config/genesis.json" "$h/config/genesis.json"
  setting "$h" config p2p.persistent_peers "$PEERS"
  setting "$h" config p2p.laddr "tcp://$bind:$(port 26656 100 "$i")"
  setting "$h" config p2p.addr_book_strict false      # private addresses
  setting "$h" config p2p.allow_duplicate_ip true     # native: one address for all
  setting "$h" config rpc.laddr "tcp://$bind:$(port 26657 0 "$i")"
  setting "$h" config rpc.pprof_laddr ""
  setting "$h" config consensus.timeout_commit "$BLOCK_TIME"
  setting "$h" config instrumentation.prometheus true
  setting "$h" config instrumentation.prometheus_listen_addr "$bind:$(port 26660 400 "$i")"
  setting "$h" app grpc.address "$bind:$(port 9090 200 "$i")"
  setting "$h" app api.enable true
  setting "$h" app api.address "tcp://$bind:$(port 1317 300 "$i")"
  # Metrics of the SDK modules, on /metrics?format=prometheus of the REST port.
  setting "$h" app telemetry.enabled true
  setting "$h" app telemetry.prometheus-retention-time 60
  setting "$h" app state-sync.snapshot-interval 20
  setting "$h" app state-sync.snapshot-keep-recent 3
  setting "$h" client chain-id "$CHAIN_ID"
  setting "$h" client node "tcp://$(host "$i"):$(port 26657 0 "$i")"
}
pids=
for n in $NODES; do configure "$n" & pids="$pids $!"; done
for pid in $pids; do wait "$pid"; done # stops the script if one of them failed
setting "$ACCOUNTS" client chain-id "$CHAIN_ID"
setting "$ACCOUNTS" client keyring-backend test
setting "$ACCOUNTS" client node "tcp://$(host 0):$(port 26657 0 0)"

touch "$OUT/.complete"
echo "created network $CHAIN_ID with 4 validators in $OUT"
