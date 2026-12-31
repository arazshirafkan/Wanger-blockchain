#!/bin/sh
# Generate the Go code of the Wanger modules from chain/proto. Usage: scripts/proto.sh [check]
set -eu
cd "$(dirname "$0")/../chain"
bin=$(pwd)/../build/tools
mkdir -p "$bin"
GOBIN=$bin go install github.com/bufbuild/buf/cmd/buf@v1.76.0
GOBIN=$bin go install github.com/cosmos/gogoproto/protoc-gen-gocosmos@v1.7.2
GOBIN=$bin go install github.com/grpc-ecosystem/grpc-gateway/protoc-gen-grpc-gateway@v1.16.0
PATH=$bin:$PATH
cd proto
buf lint
rm -rf .gen
buf generate
out=.gen/github.com/arazshirafkan/Wanger-blockchain/chain/x
if [ "${1:-}" = check ]; then
  for f in $(cd $out && find . -name '*.go'); do cmp "$out/$f" "../x/$f"; done
else
  cp -r $out/. ../x/
fi
rm -rf .gen
