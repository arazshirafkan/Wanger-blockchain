#!/bin/sh
# Run wangerd against the running devnet as the test users alice and bob, e.g.
#   devnet/wangerd.sh query bank balances "$(devnet/wangerd.sh keys show alice -a)"
#   devnet/wangerd.sh tx bank send alice <address> 1000uwang --fees 5000uwang -y
set -eu
exec docker compose -f "$(dirname "$0")/docker-compose.yml" run --rm -T --quiet-pull cli "$@" --home /network/accounts
