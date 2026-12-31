#!/bin/sh
# The way of a user through the running rehearsal, in a real browser: new wallet, faucet, payment, explorer, stake, vote.
# Needs npm ci and the Chromium of Playwright.
set -eu
cd "$(dirname "$0")/../.."
WANGER_DIR=$(mktemp -d); export WANGER_DIR WANGER_HOME=$WANGER_DIR/home
trap 'rm -rf "$WANGER_DIR"' EXIT
chmod 755 "$WANGER_DIR"; mkdir "$WANGER_HOME"
docker run --rm -u 0 -v wanger-testnet_network:/n:ro -v "$WANGER_HOME:/out" wanger/wangerd-tools:devnet \
  sh -c "cp /n/accounts/alice.mnemonic /out/ && chown $(id -u) /out/*"
export WANGERD="$PWD/deploy/testnet/wangerd.sh" WANGER_CHAIN_ID=wanger-local-1 WANGER_REST=http://127.0.0.1:18080
export EXPLORER_URL=http://127.0.0.1:18081 WALLET_URL=http://127.0.0.1:18082
npx playwright test -c web/tests "$@"
