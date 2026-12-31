#!/bin/sh
# Create the files of the rehearsal in deploy/testnet: 4 validators behind 5 sentries, a remote signer, a seed, a public RPC node and an
# archive. Test keys only. It uses the commands that independent operators would use, but one computer holds all keys: this
# is a rehearsal, not a decentralised network.
set -eu
OUT=${OUT:-/network} CHAIN_ID=wanger-local-1 NETWORK=local
HERE=$(cd "$(dirname "$0")" && pwd)
CONFIGURE=${CONFIGURE:-$HERE/configure.sh}
if [ -f "$OUT/.complete" ]; then echo "files exist already"; exit 0; fi

VALIDATORS="val0 val1 val2 val3"
quiet() { if ! out=$("$@" 2>&1); then echo "failed: $*" >&2; echo "$out" >&2; exit 1; fi; }
key() { # key <name> <home>: a new test account, prints its address
  wangerd keys add "$1" --home "$2" --keyring-backend test --output json 2>/dev/null > "$2/$1.json"
  sed -n 's/.*"mnemonic":"\([^"]*\)".*/\1/p' "$2/$1.json" > "$2/$1.mnemonic"
  chmod 600 "$2/$1.mnemonic"; rm "$2/$1.json"
  wangerd keys show "$1" -a --home "$2" --keyring-backend test
}
id() { wangerd comet show-node-id --home "$OUT/$1"; }

for n in $VALIDATORS sentry0a sentry0b sentry1 sentry2 sentry3 seed rpc archive; do
  quiet wangerd init "$n" --chain-id "$CHAIN_ID" --home "$OUT/$n"
done
mkdir -p "$OUT/accounts" "$OUT/faucet" "$OUT/val0/config/gentx" "$OUT/signer0"

genesis=$OUT/val0
quiet wangerd genesis apply-network "$NETWORK" --home "$genesis"
fund() { wangerd genesis add-genesis-account "$1" "$2uwang" --home "$genesis"; }
for v in $VALIDATORS; do fund "$(key operator "$OUT/$v")" 1000000000000; done
for name in alice bob; do fund "$(key $name "$OUT/accounts")" 100000000000; done
fund "$(key faucet "$OUT/faucet")" 100000000000
for v in $VALIDATORS; do
  [ "$v" = val0 ] || cp "$genesis/config/genesis.json" "$OUT/$v/config/genesis.json"
  quiet wangerd genesis gentx operator 500000000000uwang --chain-id "$CHAIN_ID" --moniker "$v" --commission-rate 0.05 \
    --commission-max-rate 0.20 --commission-max-change-rate 0.01 --ip 192.0.2.1 --home "$OUT/$v" --keyring-backend test \
    --output-document "$genesis/config/gentx/$v.json"
done
quiet wangerd genesis collect-gentxs --home "$genesis"
wangerd genesis check-network "$NETWORK" --home "$genesis"
for n in "$OUT"/*/config; do [ "$n" = "$genesis/config" ] || cp "$genesis/config/genesis.json" "$n/genesis.json"; done

export PRIVATE_NETWORK=yes SNAPSHOT_INTERVAL=50
SEEDS=$(id seed)@172.31.0.15:26656
configure() { "$CONFIGURE" "$@"; }
sentry() { # sentry <name> <validator> <private network> <public ip> <other sentry of this validator> <last part of its private ip>
  PEERS=$(id "$2")@172.31.$3.2:26656${5:+,$5} METRICS_BIND=172.31.$3.$6 PRIVATE_IDS=$(id "$2") SEEDS=$SEEDS EXTERNAL_ADDRESS=$4:26656 configure sentry "$OUT/$1"
}
# The key of val0 is not on the validator but in the signer.
mv "$OUT/val0/config/priv_validator_key.json" "$OUT/val0/data/priv_validator_state.json" "$OUT/signer0/"
signer=$(wanger-signer init --home "$OUT/signer0")
wanger-signer id "$OUT/val0/config/node_key.json" --home "$OUT/signer0" > "$OUT/signer0/node_id"
METRICS_BIND=0.0.0.0 SIGNER=noise://$signer@172.31.5.2:26659 PEERS=$(id sentry0a)@172.31.1.10:26656,$(id sentry0b)@172.31.1.11:26656 configure validator "$OUT/val0"
sentry sentry0a val0 1 172.31.0.10 "$(id sentry0b)@172.31.0.11:26656" 10
sentry sentry0b val0 1 172.31.0.11 "$(id sentry0a)@172.31.0.10:26656" 11
for i in 1 2 3; do
  METRICS_BIND=0.0.0.0 PEERS=$(id "sentry$i")@172.31.$((i + 1)).10:26656 configure validator "$OUT/val$i"
  sentry "sentry$i" "val$i" $((i + 1)) 172.31.0.1$((i + 1)) "" 10
done
METRICS_BIND=172.31.7.15 EXTERNAL_ADDRESS=172.31.0.15:26656 configure seed "$OUT/seed"
SEEDS=$SEEDS EXTERNAL_ADDRESS=172.31.0.16:26656 API_BIND=172.31.6.2 METRICS_BIND=172.31.6.2 configure rpc-public "$OUT/rpc"
SEEDS=$SEEDS EXTERNAL_ADDRESS=172.31.0.17:26656 METRICS_BIND=172.31.7.17 configure archive "$OUT/archive"
for n in "$OUT"/*/config/config.toml; do sed -i 's/^timeout_commit = .*/timeout_commit = "1s"/' "$n"; done
wangerd config set client chain-id "$CHAIN_ID" --home "$OUT/accounts" 
wangerd config set client keyring-backend test --home "$OUT/accounts"
wangerd config set client node tcp://rpc:26657 --home "$OUT/accounts"
touch "$OUT/.complete"
