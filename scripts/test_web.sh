#!/bin/sh
# Browser tests of explorer and wallet against a fresh network. Needs build/wangerd and "npm ci".
set -eu
cd "$(dirname "$0")/.."
(cd gateway && go build -o ../build/ ./cmd/...)
npm run build -w @wanger/sdk
for part in @wanger/sdk @wanger/web @wanger/explorer @wanger/wallet; do npm run check -w $part; done
npm test -w @wanger/web
npm run build -w @wanger/explorer
npm run build -w @wanger/wallet
scripts/with_network.sh npx playwright test -c web/tests "$@"
