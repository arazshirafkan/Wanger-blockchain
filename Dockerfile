# syntax=docker/dockerfile:1
# Targets: "node" (default, no shell) runs a node; "signer" holds a validator key; "tools" adds a shell and the scripts for test networks.
FROM golang:1.26.12-alpine@sha256:4d2cf55d41880773be5cf6ad35fbdd53d3555d44e476a7892594482eac973bbe AS build
WORKDIR /src/chain
ENV CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS=-mod=readonly
COPY chain/go.mod chain/go.sum ./
COPY chain/third_party ./third_party
# Behind a TLS-inspecting proxy: docker build --secret id=extra_ca,src=/path/ca.crt
RUN --mount=type=secret,id=extra_ca \
    if [ -f /run/secrets/extra_ca ]; then export SSL_CERT_FILE=/run/secrets/extra_ca; fi; go mod download
COPY chain/ ./
# GO_TAGS and GO_DEFECT are for the upgrade rehearsal only.
ARG VERSION=dev COMMIT=unknown GO_TAGS= GO_DEFECT=
RUN --mount=type=cache,target=/root/.cache/go-build go build -tags "${GO_TAGS}" -trimpath -buildvcs=false -o /out/ -ldflags "-s -w -buildid= \
    -X github.com/cosmos/cosmos-sdk/version.Name=wanger -X github.com/cosmos/cosmos-sdk/version.AppName=wangerd \
    -X github.com/cosmos/cosmos-sdk/version.Version=${VERSION} -X github.com/cosmos/cosmos-sdk/version.Commit=${COMMIT} \
    -X github.com/arazshirafkan/Wanger-blockchain/chain/app.rehearsalDefect=${GO_DEFECT}" ./cmd/wangerd ./cmd/wanger-signer

FROM alpine:3.22@sha256:49340b346798875b5592e5d420241f2f9cfba5f47e62ebb1446a1b34734e898f AS tools
COPY --from=build /out/wangerd /usr/bin/wangerd
COPY --from=build /out/wanger-signer /usr/bin/wanger-signer
COPY devnet/scripts/init.sh /usr/bin/init-devnet
COPY deploy/configure.sh deploy/testnet/init.sh /opt/wanger/
# Empty volumes take the owner of the directory they are mounted on.
RUN for d in node0 node1 node2 node3 accounts state; do mkdir -p /network/$d; done && chown -R 65532:65532 /network
USER 65532:65532
ENV HOME=/tmp

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS signer
COPY --from=build /out/wanger-signer /usr/bin/wanger-signer
ENTRYPOINT ["/usr/bin/wanger-signer"]

FROM gcr.io/distroless/static-debian12:nonroot@sha256:afa5c872c891853ca7fcf1f12c3edb23f7eeef36189728842dd51042ff57f7ab AS node
COPY --from=build /out/wangerd /usr/bin/wangerd
# p2p, rpc, grpc, rest, metrics
EXPOSE 26656 26657 9090 1317 26660
ENTRYPOINT ["/usr/bin/wangerd"]
CMD ["start", "--home", "/node"]
