# Transactions

Standard Cosmos SDK v0.55 transactions, so existing Cosmos tools work after the prefix and denomination are set.

| Item | Value |
|---|---|
| Encoding | Protocol Buffers (`cosmos.tx.v1beta1.TxRaw`) |
| Signature | secp256k1; signing modes direct, direct-aux and Amino JSON |
| Account address | Bech32 `wanger1...`; validators `wangervaloper1...`, consensus keys `wangervalcons1...` |
| Key derivation | BIP-39 and BIP-44, coin type 1, for all test networks |
| Replay protection | chain id, account number and account sequence are signed |
| Amounts | whole numbers of `uwang`; 1 WANG = 1,000,000 uwang |

| Failure | Codespace `sdk`, code | Fee charged |
|---|---|---|
| Wrong signature, chain id or account number | 4 unauthorized | no |
| Wrong sequence, or sent twice | 32 | no |
| Fee below the floor of the chain, or in another token | 13 | no |
| Balance too small for the fee | 5 insufficient funds | no |
| Balance too small for the amount | 5 insufficient funds | yes |
| Zero or negative amount | 10 invalid coins | yes |
| Address of another chain | 7 invalid address | yes |

The rows are covered by `chain/app/app_test.go`. "Yes" applies when the transaction gets into a block; the mempool of an
honest node refuses most of these before.

**Accepted is not final.** Code 0 from `broadcast_tx_sync` means that a node checked the transaction. Only a block makes it
final. When the mempool of the node is full, CometBFT v0.40.1 can answer 0 and still drop the transaction
([load report](../operations/LOAD_TEST_REPORT.md)). A client must ask for the hash and send the same bytes again if it is in
no block; that is safe, because the sequence allows it only once.

## By hand on the devnet

```sh
BOB=$(devnet/wangerd.sh keys show bob -a)
devnet/wangerd.sh tx bank send alice "$BOB" 1000uwang --fees 5000uwang -y   # prints the transaction hash
devnet/wangerd.sh query wait-tx <hash>
devnet/wangerd.sh query bank balances "$BOB"
```

With `--generate-only`, `tx sign` and `tx broadcast` the steps can run on separate machines.
