#!/bin/bash
# Build a throwaway genesis for the public testnet profile with new keys, check it, start nothing, and show that known keys are refused.
# Usage: scripts/check_candidate.sh <wangerd> <directory>   Writes network-parameters.json into the directory.
set -euo pipefail
wangerd=$(realpath "$1") out=$(realpath "$2")
home=$(mktemp -d)
trap 'rm -rf "$home"' EXIT
chain=wanger-testnet-1 time=2030-01-01T00:00:00Z
w() { "$wangerd" "$@" --home "$home/desk"; }
w init desk --chain-id $chain > /dev/null 2>&1
w genesis apply-network testnet > /dev/null
mkdir "$home/gentxs"
echo "address,uwang,purpose" > "$home/accounts.csv"
for i in 1 2 3 4; do
  "$wangerd" init "v$i" --home "$home/v$i" --chain-id $chain > /dev/null 2>&1
  w keys add "v$i" --keyring-backend test > /dev/null 2>&1
  address=$(w keys show "v$i" -a --keyring-backend test)
  echo "$address,20000000,validator $i" >> "$home/accounts.csv"
  w genesis add-genesis-account "$address" 20000000uwang > /dev/null
  w genesis gentx "v$i" 10000000uwang --chain-id $chain --moniker "v$i" --pubkey "$("$wangerd" comet show-validator --home "$home/v$i")" \
    --node-id "$("$wangerd" comet show-node-id --home "$home/v$i")" --ip 192.0.2.1 --keyring-backend test --output-document "$home/gentxs/$i.json" 2> /dev/null
done
build() { "$wangerd" genesis build testnet --accounts "$1" --gentxs "$home/gentxs" --time $time --output "$2" --home "$home/none"; }
build "$home/accounts.csv" "$home/genesis.json" > "$home/log" 2>&1 || { cat "$home/log"; exit 1; }
echo "ok: a genesis for $chain with four new validators can be built and passes all checks"
build "$home/accounts.csv" "$home/again.json" > /dev/null 2>&1
cmp "$home/genesis.json" "$home/again.json" && echo "ok: the same inputs give the same bytes"
cp "$home/genesis.json" "$home/desk/config/genesis.json"
w genesis check-network testnet > /dev/null && echo "ok: check-network accepts it"

# The first account of the best known test phrase in the world.
words="abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
known=$(echo "$words" | w keys add known --recover --keyring-backend test --output json 2> /dev/null | sed -n 's/.*"address":"\([^"]*\)".*/\1/p')
[ -n "$known" ] || { echo "FAILED: no address from the test phrase"; exit 1; }
(cat "$home/accounts.csv"; echo "$known,1000000,mistake") > "$home/bad.csv"
if build "$home/bad.csv" "$home/bad.json" > "$home/log" 2>&1; then echo "FAILED: a genesis with a published key was accepted"; exit 1; fi
grep -qi "known\|published" "$home/log" || { echo "FAILED: refused for another reason:"; cat "$home/log"; exit 1; }
echo "ok: an account of a published phrase is refused"

python3 - "$home/genesis.json" "$out/network-parameters.json" <<'PY'
import json, sys
genesis = json.load(open(sys.argv[1]))
state = genesis["app_state"]
parameters = {name: state[name]["params"] for name in sorted(state) if isinstance(state[name], dict) and "params" in state[name]}
json.dump({"chain_id": genesis["chain_id"], "denominations": state["bank"]["denom_metadata"], "consensus": genesis["consensus"]["params"], "modules": parameters},
          open(sys.argv[2], "w"), indent=1, sort_keys=True)
PY
echo "ok: network-parameters.json has the parameters of $(python3 -c 'import json,sys; print(len(json.load(open(sys.argv[1]))["modules"]))' "$out/network-parameters.json") modules"
