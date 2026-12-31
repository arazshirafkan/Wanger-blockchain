# Third-party notices

`chain/app/app.go`, `chain/app/export.go`, `chain/app/sim_test.go` and `chain/cmd/wangerd` are adapted from `simapp` of the
[Cosmos SDK](https://github.com/cosmos/cosmos-sdk) v0.55.2, Apache License 2.0
([text](docs/third-party-licences/cosmos-sdk-Apache-2.0.txt)). This licence covers what comes from the Cosmos SDK, not the rest of this repository. Changes: modules removed, own names and parameters, optional features
switched off, additional checks.

`chain/third_party/openpgp` has the import path of `golang.org/x/crypto/openpgp` and passes calls to
[ProtonMail/go-crypto](https://github.com/ProtonMail/go-crypto) (BSD 3-Clause). It copies no code of either.

The monitoring uses unmodified container images of Prometheus, Alertmanager, node exporter and blackbox exporter
(Apache-2.0) and Grafana (AGPL-3.0). They are downloaded, not distributed with this repository.

The images of the pages and the proxy contain nginx (BSD 2-Clause) and Alpine packages; the pages contain React, uqr, `@noble` and `@scure` (MIT), `@bufbuild/protobuf` and `@sd-jwt` (Apache-2.0), and what
`package-lock.json` lists. The test of IBC runs cosmos/relayer (Apache-2.0) without copying from it.

All other dependencies are listed in the `go.mod` files, `package-lock.json` and `sdk/python/requirements.lock` and keep their own licences.
