#!/bin/sh
# Everything together, from nothing to an upgraded network (about 20 minutes). It starts a NEW rehearsal: an old one is deleted.
# Needs: make docker docker-services docker-rehearsal sdk-tools, and the Chromium of Playwright. IBC has two networks of its own: make test-ibc.
set -eu
cd "$(dirname "$0")/../.."
say() { printf '\n== %s\n' "$*"; }
compose() { docker compose -f deploy/testnet/compose.yml -f deploy/testnet/monitoring.yml "$@"; }

say "1-8 validators, sentries, signer, monitoring, indexer in the gateway, explorer, wallet"
compose --profile cli down --volumes > /dev/null 2>&1
docker compose -f deploy/testnet/compose.yml up -d --wait --wait-timeout 180 > /dev/null 2>&1 || { compose ps -a; exit 1; }
make testnet-monitoring-up > /dev/null 2>&1
alice=$(deploy/testnet/wangerd.sh keys show alice -a)
balance() {
  sdk/python/.venv/bin/python -c "import sys; from wanger_sdk import Client, Network; print(Client.connect(Network('wanger-local-1', 'http://127.0.0.1:18080')).balance(sys.argv[1]))" "$1"
}
before=$(balance "$alice")
echo "ok: the Python SDK sees $before uwang"

say "9-20 new wallet, test tokens, payment, explorer, stake, proposal, vote, result, in a browser"
sh deploy/testnet/journey.sh
after=$(balance "$alice")
[ "$after" -lt "$before" ] || { echo "FAILED: the balance of alice did not change"; exit 1; }
echo "ok: the Python SDK sees $after uwang after the payments"

say "21-22 stop and restart nodes, cut off validators, recover"
python3 deploy/testnet/verify.py

say "23-24 upgrade by vote, same state everywhere"
python3 deploy/testnet/verify.py upgrade
[ "$(balance "$alice")" -gt 0 ] || { echo "FAILED: the balance is lost"; exit 1; }
echo "ok: all 24 steps"
