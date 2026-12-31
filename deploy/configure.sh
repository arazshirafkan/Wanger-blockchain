#!/bin/sh
# Configure an initialised node for one role. Run it again after every change: it always writes the same values.
#
#   deploy/configure.sh <role> <home>
#
# Roles: validator     talks to its own sentries only, no API
#        sentry        faces the internet for a validator, hides its address, offers snapshots
#        seed          tells new nodes about others
#        rpc-public    answers strangers, always behind deploy/nginx/rpc.conf
#        rpc-private   answers your own services such as the gateway
#        archive       keeps every state, for research and your own services
#
# Settings from the environment:
#   PEERS             nodes to stay connected to: id@host:port, separated by commas. A validator: its sentries. A sentry: its validator
#   PRIVATE_IDS       ids that must never be told to others. A sentry: the id of its validator
#   SEEDS             seed nodes
#   EXTERNAL_ADDRESS  how others reach this node: host:port. Not for a validator
#   P2P_BIND          address to listen on for other nodes      (default 0.0.0.0)
#   API_BIND          address for RPC, REST and gRPC            (default 127.0.0.1)
#   METRICS_BIND      address for metrics, an internal network  (default 127.0.0.1)
#   SIGNER            noise://<id of the signer>@<private ip>:26659, docs/security/REMOTE_SIGNER.md
#   SNAPSHOT_INTERVAL blocks between two snapshots of a sentry  (default 1000)
#   PRIVATE_NETWORK   yes: peers may have private addresses. Only for networks on one site
set -eu

usage() { sed -n '2,/^set -eu/{/^set -eu/d;s/^# \{0,1\}//;p;}' "$0" >&2; exit 2; }
[ $# = 2 ] || usage
role=$1 home=$2
PEERS=${PEERS:-} PRIVATE_IDS=${PRIVATE_IDS:-} SEEDS=${SEEDS:-} EXTERNAL_ADDRESS=${EXTERNAL_ADDRESS:-} SIGNER=${SIGNER:-}
P2P_BIND=${P2P_BIND:-0.0.0.0} API_BIND=${API_BIND:-127.0.0.1} METRICS_BIND=${METRICS_BIND:-127.0.0.1}
stop() { echo "configure.sh: $*" >&2; exit 1; }

for file in config app; do [ -f "$home/config/$file.toml" ] || stop "run \"wangerd init\" for $home first"; done
case "$PEERS$PRIVATE_IDS$SEEDS$EXTERNAL_ADDRESS$SIGNER$P2P_BIND$API_BIND$METRICS_BIND" in
  *[!A-Za-z0-9@:.,/_-]*) stop "a setting contains a character that does not belong there" ;;
esac

# Defaults of the roles.
pex=true seed=false api=false indexer=null pruning=default snapshots=0 inbound=40 outbound=10 rpc_connections=50
case $role in
  validator)
    [ -n "$PEERS" ] || stop "a validator needs PEERS: its sentries"
    [ -z "$EXTERNAL_ADDRESS$SEEDS" ] || stop "a validator must not be announced: no EXTERNAL_ADDRESS, no SEEDS"
    [ "$API_BIND" = 127.0.0.1 ] || stop "the API of a validator stays on 127.0.0.1"
    pex=false inbound=10 ;;
  sentry)
    [ -n "$PRIVATE_IDS" ] || stop "a sentry needs PRIVATE_IDS: the id of its validator"
    [ "$API_BIND" = 127.0.0.1 ] || stop "a sentry serves no API to others"
    snapshots=${SNAPSHOT_INTERVAL:-1000} ;;
  seed) seed=true inbound=200 ;;
  rpc-public) api=true indexer=kv rpc_connections=300 ;;
  rpc-private) api=true indexer=kv ;;
  archive) api=true indexer=kv pruning=nothing ;;
  *) usage ;;
esac
[ "$role" = validator ] || [ -z "$SIGNER" ] || stop "only a validator has a SIGNER"
case $SIGNER in "" | noise://*) ;; *) stop "SIGNER must begin with noise://: other connections prove nothing" ;; esac
strict=true; [ "${PRIVATE_NETWORK:-}" != yes ] || strict=false
# Peers of a validator and its sentry are never dropped, however full the node is.
keep=$PRIVATE_IDS; [ "$role" != validator ] || keep=$(echo "$PEERS" | tr , '\n' | cut -d@ -f1 | paste -sd, -)

# apply <file>: reads lines "section key value" and changes exactly these keys. A key that does not exist stops the script.
apply() {
  awk -v settings="$(cat)" '
    BEGIN {
      n = split(settings, lines, "\n")
      for (i = 1; i <= n; i++) if (split(lines[i], f, " ") >= 2) {
        value = lines[i]; sub(/^ *[^ ]+ +[^ ]+ */, "", value); want[f[1] "." f[2]] = value
      }
      section = "-"
    }
    /^\[/ { section = $1; sub(/^[[]+/, "", section); sub(/[]].*$/, "", section) }
    {
      key = $1
      if ($2 == "=" && (section "." key) in want) { print key " = " want[section "." key]; delete want[section "." key]; next }
      print
    }
    END { for (k in want) { print "configure.sh: no setting " k > "/dev/stderr"; bad = 1 } exit bad }
  ' "$1" > "$1.new" || { rm -f "$1.new"; exit 1; }
  chmod 600 "$1.new"
  mv "$1.new" "$1"
}

apply "$home/config/config.toml" <<EOF
- priv_validator_laddr "$SIGNER"
p2p laddr "tcp://$P2P_BIND:26656"
p2p external_address "$EXTERNAL_ADDRESS"
p2p persistent_peers "$PEERS"
p2p seeds "$SEEDS"
p2p private_peer_ids "$PRIVATE_IDS"
p2p unconditional_peer_ids "$keep"
p2p pex $pex
p2p seed_mode $seed
p2p addr_book_strict $strict
p2p allow_duplicate_ip false
p2p max_num_inbound_peers $inbound
p2p max_num_outbound_peers $outbound
rpc laddr "tcp://$API_BIND:26657"
rpc grpc_laddr ""
rpc unsafe false
rpc pprof_laddr ""
rpc cors_allowed_origins []
rpc max_open_connections $rpc_connections
rpc max_subscription_clients 50
rpc max_subscriptions_per_client 5
rpc experimental_close_on_slow_client true
rpc timeout_broadcast_tx_commit "3s"
rpc max_request_batch_size 10
rpc max_body_bytes 300000
rpc max_header_bytes 16384
tx_index indexer "$indexer"
instrumentation prometheus true
instrumentation prometheus_listen_addr "$METRICS_BIND:26660"
EOF
apply "$home/config/app.toml" <<EOF
- pruning "$pruning"
api enable $api
api swagger false
api address "tcp://$API_BIND:1317"
api max-open-connections 200
api enabled-unsafe-cors false
grpc enable $api
grpc address "$API_BIND:9090"
grpc-web enable false
state-sync snapshot-interval $snapshots
state-sync snapshot-keep-recent 2
EOF
echo "$home is configured as $role"
