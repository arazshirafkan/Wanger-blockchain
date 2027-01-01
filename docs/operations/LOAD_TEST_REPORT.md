# Load test report

**These numbers describe one computer, not a network.** Four validators, the load generator and all clients shared 4 CPU
cores, one disk and a loopback network without delay. A real network has more CPU for each node, and slower connections
between them. Do not use these numbers to promise anything about a public network.

| | |
|---|---|
| Date | 2026-12-31 |
| Computer | Cloud machine: 4 cores of an Intel Xeon at 2.1 GHz, 15 GiB memory, Linux 6.18 |
| Software | Commit `c01aff5`, integration profile: 500 ms pause between blocks, 40,000,000 gas for each block |
| Load | Signed transfers with one message and 120,000 gas, 4000 accounts (1000 for RPC and faults), sent to three of the four nodes with `broadcast_tx_sync` |
| Latency | From sending until the transaction is seen in a block |
| Repeat it | `make test-load`, `make test-soak`; `LOAD_OUT=<file>` keeps the raw data. A weekly GitHub workflow runs both and never blocks a pull request |

The local devnet and a testnet use longer pauses between blocks, so their latency is higher.

## The release candidate, and the supported rate

2026-12-31, commit `5544b1b`, same computer and settings. Raw data: [load-2026-12-31-v3.jsonl](data/load-2026-12-31-v3.jsonl).

**Supported on this computer: 200 transfers per second.** Every run so far took that without loss and with a latency under 1.1 s. 400 is at the edge: earlier runs took all of it
in time, this one 324 per second with a growing queue. Nothing was lost at 400. Beyond that is overload. A real network needs its own measurement.

| Offered per s | In blocks per s | Block time ms | Latency p50 ms | p95 | p99 | Errors | Memory MiB (max) | Backlog gone after s | Accepted, never in a block |
|---|---|---|---|---|---|---|---|---|---|
| 25 | 24 | 715 | 580 | 900 | 944 | 0% | 398 | 0.31 | 0 of 500 |
| 100 | 96 | 746 | 639 | 1002 | 1089 | 0% | 379 | 0.93 | 0 of 2003 |
| 200 | 192 | 726 | 588 | 941 | 1039 | 0% | 493 | 0.71 | 0 of 4006 |
| 400 | 324 | 861 | 1363 | 3201 | 3602 | 0% | 643 | 3.47 | 0 of 8019 |
| 800 | 145 | 2093 | 8446 | 14689 | 14752 | 22.05% | 824 | 28.72 | 865 of 12527 |
| 1600 | 111 | 2757 | 11654 | 17559 | 17819 | 50.31% | 1000 | 52.92 | 840 of 15965 |

- This run was slower than the earlier ones everywhere, also for queries (1,085 to 5,907 answers per second instead of 1,524 to 8,364). The computer is shared, so runs differ by a
  quarter or more. One run cannot say whether the software got slower.
- Faults at 100 per second: a killed node caught up after 5.3 s, a frozen validator after 2.4 s, two missing validators stopped the chain until 2.4 s after their return, a new node was
  ready from a snapshot after 8.1 s, a node with a full disk after 21 s. All nodes had the same state each time.
- "Accepted, never in a block" counts what this generator lost, because it sends once and never looks again. What clients of our SDKs see is the next table.

### Does every client learn the truth?

`make test-reliability`: 30 seconds of payments for each rate, each followed by the Go SDK to its end; then every block is read and compared with what the clients were told, and every
balance and sequence is computed again. Raw data: [reliability-2026-12-31.jsonl](data/reliability-2026-12-31.jsonl).

| Offered per s | Signed | First answer: accepted, full, sequence | In a block | Expired with proof | Without an end | Twice | Told wrong | Wrong balances | In blocks per s | Until the client knows, p50 / p99 |
|---|---|---|---|---|---|---|---|---|---|---|
| 100 | 2,997 | 2,997, 0, 0 | 2,997 | 0 | 0 | 0 | 0 | 0 | 96 | 1.1 / 1.3 s |
| 200 | 5,997 | 5,997, 0, 0 | 5,997 | 0 | 0 | 0 | 0 | 0 | 173 | 1.4 / 2.9 s |
| 400 | 11,997 | 9,130, 2,735, 132 | 11,997 | 0 | 0 | 0 | 0 | 0 | 108 | 50.7 / 73.2 s |
| 800 | 18,000 | 16,110, 1,890, 0 | 17,997 | 3 | 0 | 0 | 0 | 0 | 91 | 117.7 / 175.0 s |
| 1600 | 18,294 | 16,598, 1,696, 0 | 17,922 | 372 | 0 | 0 | 0 | 0 | 92 | 112.6 / 181.7 s |

All 57,285 payments have a proven end. The clients run on the same four cores, so the overload begins earlier than in the table above: at 400 already. At 800 and 1600 the 6000 accounts
were all busy, so fewer payments were signed than the rate says.

"Until the client knows" is the time to the proven end. "In blocks per s" counts until the last payment has its end.

**A smaller mempool does not repair the overload** (F12). 800 per second, two runs for 5000 and 1000 places, one for 2000 ([raw data](data/mempool-size-2026-12-31.jsonl)):

| Places | In blocks per s | Expired, so to be paid again | p99 until the client knows |
|---|---|---|---|
| 5000 (default) | 109 to 121 | 0 | 135 to 146 s |
| 2000 | 134 | 658 of 20,760 | 123 s |
| 1000 | 143 to 148 | 1107 of 20,580; 2825 of 21,186 | 96 to 111 s |

It gains a quarter and lets 3 to 13% of the payments expire. The default stays.

### Memory over time

The first try of a 24-hour run ended after two hours, because the computer was stopped from outside. Until then every one of the 11 nodes had grown by about 3 MiB a minute at one payment
per second, in a straight line, from 290 to 655 MiB ([raw data](data/endurance-2026-12-31-stopped.jsonl)). The cause is the cache of the state tree. Four validators in one network,
100 payments per second for 10 minutes, only the cache differs:

| `iavl-cache-size` | Memory at the end | |
|---|---|---|
| 781,250, default of the SDK | 1146 MiB | still growing |
| 100,000, **our default now** | 491 to 536 MiB | level after 5 minutes |
| 20,000 | 414 MiB | level |
| 1,000 | 352 MiB | level |

It changes no result, only memory and speed. The limit holds **for each store**, so with little traffic the stores need hours to fill:

| Hours at one payment per second | Largest node, MiB | All nodes, MiB |
|---|---|---|
| 0 | 234 | 2699 |
| 1 | 443 | 4960 |
| 3 | 677 | 7644 |
| 5 | 751 | 8550 |
| 8 | 799 | 8716 |
| 10 | 808 | 8843 |
| 14 | 753 | 8781 |

From hour 5 on it is level. These are 12 programs of `wangerd` on one computer; plan at least 2 GB for a small node.

### The long run

**No run of 24 hours was completed.** The second try, on commit `15918ca`, ran 14 hours and 47 minutes, then the cloud stopped the whole computer. Raw samples: [data](data/endurance-2027-01-01-stopped.jsonl).

| | |
|---|---|
| Payments | 51,151 accepted, all proven in a block by the client; half of them within 1.9 s, 99% within 2.9 s, the slowest 84 s during a planned fault |
| Blocks | 35,298, one in 1.5 s, all four validators present except during planned faults |
| Planned faults | 5 of 8 came: signer twice, validator, gateway, RPC node. Each alert came and ended 6 to 10 s after the repair |
| Disk | about 48 MiB an hour for the largest node. `data_all_mib` in the samples counts four nodes, one of each kind, not all |
| The stop itself | nothing could end in order. All nodes went on from block 35,298. Afterwards every block was read: all 51,151 payments are there, none twice, none failed |
| Found | the RPC node did not start again, because a helper had taken its address (F39). Repaired, `make testnet-restart` |

To complete it: a computer that stays on, 4 CPUs, 16 GB of memory and 20 GB of free disk. `make testnet-up testnet-monitoring-up sdk-tools`, then
`sdk/python/.venv/bin/python deploy/testnet/endurance.py 24 out.jsonl`. Only a last line with `"passed": true` counts.

The cache changes speed, not results. With a state of many gigabytes a bigger one may be faster: not measured. **A node that exists keeps its old value**: set it in `app.toml`.

## Measured again after the master build

2026-12-31, commit `7c48827`, same computer and settings, with the modules `fees`, `identity`, `assets` and IBC. Raw data:
[load-2026-12-31-v2.jsonl](data/load-2026-12-31-v2.jsonl). The tables further down are from milestone 2; their raw data was not kept in the repository.

| Offered per s | In blocks per s | Block time ms | Latency p50 ms | p95 | p99 | Errors | CPU cores per node | Memory MiB (max) | Backlog gone after s | Accepted, never in a block |
|---|---|---|---|---|---|---|---|---|---|---|
| 25 | 24.46 | 673 | 539 | 849 | 910 | 0% | 0.14 | 396 | 0.51 | 0 of 500 |
| 100 | 99.1 | 672 | 526 | 843 | 906 | 0% | 0.29 | 392 | 0.72 | 0 of 2003 |
| 200 | 196.21 | 686 | 545 | 870 | 932 | 0% | 0.43 | 464 | 0.62 | 0 of 4003 |
| 400 | 381.88 | 708 | 669 | 1300 | 1523 | 0% | 0.75 | 625 | 1.23 | 0 of 8015 |
| 800 | 181 | 1821 | 7977 | 15844 | 16299 | 22.27% | 0.86 | 831 | 31.8 | 313 of 12468 |
| 1600 | 110.79 | 2722 | 10414 | 17221 | 17388 | 48.38% | 0.86 | 1007 | 47.24 | 753 of 16538 |

- The picture is the same: everything up to 400 per second gets into blocks, beyond that the rate falls by half or more.
- Latency p99 at 400 was 1523 ms instead of 1190, and the overload numbers are somewhat worse. One run each cannot tell whether that is the new modules or chance.
- RPC: 1,524 to 8,364 answers per second, about 15% less than before. Faults: a killed node caught up in 5.3 s, a snapshot start took 12.7 s.
- The first run of `TestLoadLimits` **failed**: a full disk ended the process of a node inside a commit. The cause was a defect that could keep a node down for ever; it is fixed (F26 in
  [SECURITY_FINDINGS.md](../security/SECURITY_FINDINGS.md)). The numbers above are from before the fix, which acts only at the start of a node.
- The one-hour run was not repeated.

## Rising number of transactions

20 seconds for each step.

| Offered per s | In blocks per s | Block time ms | Latency p50 ms | p95 | p99 | Errors | CPU cores per node | Memory MiB (max) | Disk MiB per node | Backlog gone after s | Accepted, never in a block |
|---|---|---|---|---|---|---|---|---|---|---|---|
| 25 | 24.37 | 708 | 566 | 904 | 999 | 0% | 0.11 | 341 | 7.13 | 0.51 | 0 of 500 |
| 100 | 95.3 | 717 | 583 | 941 | 1014 | 0% | 0.25 | 373 | 9.57 | 0.71 | 0 of 2003 |
| 200 | 192.29 | 673 | 502 | 823 | 895 | 0% | 0.44 | 452 | 20.79 | 0.81 | 0 of 4004 |
| 400 | 386.12 | 674 | 572 | 945 | 1190 | 0% | 0.73 | 597 | 34.02 | 0.92 | 0 of 8015 |
| 800 | 195.46 | 1581 | 7239 | 14376 | 15035 | 17.93% | 0.86 | 774 | 16.11 | 23.73 | 532 of 13168 |
| 1600 | 149.54 | 1990 | 10506 | 16781 | 16954 | 46.84% | 0.87 | 996 | 15.59 | 36.32 | 668 of 17041 |

- Up to 400 per second everything offered gets into blocks. This was the highest step without loss, not a limit that was
  looked for exactly.
- With 800 per second the network does not stay at its best rate. It **drops to half of it**: blocks are full (333 transfers use
  the whole gas), the mempool fills, and the four nodes together use 3.4 of 4 cores. After each block, every node checks
  all waiting transactions again, up to 5000. That fits the longer block time, but the share of each cause was not measured.
- The network stays correct. All nodes had the same state afterwards, and the backlog was gone within
  40 seconds.
- **Accepted transactions can get lost.** Near a full mempool about 4% of the transactions that a node had answered with
  code 0 never got into a block. In CometBFT v0.40.1 the mempool looks a second time whether it is full, after the application
  has said yes. It then drops the transaction, but the client still gets the yes. Clients must check that a transaction is in a
  block and send it again ([TRANSACTION_SPEC.md](../protocol/TRANSACTION_SPEC.md)). The alert MempoolFilling comes before that, at 4000.

## Rising number of query clients

Each client asks one node for status, block and balance without a pause, while 50 transfers per second go on. 10 seconds for
each step. 0 means less than 1 ms.

| Clients | Answers per s | p50 ms | p95 | p99 | Errors | Block time ms | Transfers per s in blocks |
|---|---|---|---|---|---|---|---|
| 1 | 1776.6 | 0 | 0 | 1 | 0 | 674 | 47.65 |
| 10 | 7396.3 | 1 | 3 | 5 | 0 | 677 | 50.47 |
| 50 | 9382.9 | 4 | 13 | 20 | 0 | 690 | 47.83 |
| 200 | 10317 | 12 | 56 | 79 | 0 | 699 | 52.25 |
| 800 | 9548.3 | 49 | 218 | 270 | 0 | 718 | 49.3 |

About 10,000 answers per second is the ceiling on this computer. More clients only wait longer. Blocks became 6% slower.

## Faults under load

| Fault at 100 transfers per s | In blocks per s | Longest gap between blocks ms | Latency p50 ms | p95 | Errors | Recovery |
|---|---|---|---|---|---|---|
| A node is killed for 10 s | 97.9 | 5031 | 739 | 4323 | 0% | caught up 5.05 s after its start |
| A validator is frozen for 15 s | 100.59 | 5028 | 724 | 4279 | 0% | caught up after 1.82 s |
| Two of four validators are frozen for 15 s | 76.99 | 15368 | 567 | 5236 | 24.05% | next block 0.41 s after they returned |
| A new node starts from a snapshot | 100.37 | 766 | 531 | 849 | 0% | ready after 10.71 s |

- One validator missing costs a pause of about 5 seconds each time it would be the proposer. Three of four go on without errors.
- With two missing the chain stops, as it must. One of the two also received transactions from the generator, so that part of the
  requests failed.

## Limits

| Resource | What happens | Recovery |
|---|---|---|
| Transaction over 1 MB | The RPC refuses the request | not needed |
| Mempool, 5000 places | `mempool is full`; the chain was stopped on purpose | 5000 transactions were in blocks 30 s after the validators returned |
| RPC connections, 900 | **1000 idle connections of one client block the RPC of a node.** Blocks go on | At once, when they are closed |
| Disk | The node stops with `no space left on device`. The other three go on, slower | 12.8 s after more space and a restart; no damage |
| Memory | Not driven to the end. Highest use of one node: 1779 MiB, after an hour ([below](#long-run)) | |

## Storage

A transfer needs about 6 KiB on each node, with the default transaction index and a snapshot every 20 blocks. At a steady
50 per second that is about 24 GiB per node and day. Pruning and the size after months were not measured.

## Long run

One hour, 50 transfers per second.

| Minutes | In blocks per s | Block time ms | Longest | Latency p50 ms | p95 | p99 | Errors | CPU cores per node | Memory MiB (max) | Disk MiB per node |
|---|---|---|---|---|---|---|---|---|---|---|
| 0 to 5 | 49.93 | 678 | 805 | 536 | 864 | 944 | 0% | 0.19 | 707 | 89.34 |
| 5 to 10 | 49.99 | 658 | 771 | 514 | 825 | 894 | 0% | 0.21 | 1116 | 86.54 |
| 10 to 15 | 49.98 | 677 | 805 | 532 | 849 | 910 | 0% | 0.24 | 1383 | 80.79 |
| 15 to 20 | 49.99 | 670 | 955 | 518 | 828 | 892 | 0% | 0.24 | 1477 | 88.55 |
| 20 to 25 | 49.97 | 668 | 793 | 521 | 830 | 890 | 0% | 0.25 | 1582 | 82.04 |
| 25 to 30 | 50.04 | 663 | 799 | 526 | 841 | 906 | 0% | 0.24 | 1614 | 87 |
| 30 to 35 | 49.97 | 674 | 951 | 536 | 853 | 928 | 0% | 0.24 | 1648 | 85.71 |
| 35 to 40 | 49.96 | 654 | 757 | 508 | 808 | 869 | 0% | 0.23 | 1687 | 83.79 |
| 40 to 45 | 50.07 | 665 | 767 | 512 | 819 | 872 | 0% | 0.23 | 1707 | 86.05 |
| 45 to 50 | 49.94 | 669 | 805 | 524 | 838 | 907 | 0% | 0.22 | 1727 | 84.29 |
| 50 to 55 | 50.06 | 665 | 804 | 525 | 836 | 909 | 0% | 0.23 | 1763 | 83.79 |
| 55 to 60 | 49.93 | 672 | 763 | 525 | 841 | 901 | 0% | 0.24 | 1779 | 86.73 |

- 180,204 transfers in 5,394 blocks, no error. All nodes had the same state after each part.
- Block time and latency did not change.
- **Memory grew from 0.7 to 1.7 GiB, fast at first and then slowly.** Most of it is the state cache of the SDK (IAVL), which keeps up to
  781,250 nodes for each store (`iavl-cache-size` in `app.toml`): a heap profile shows it. In a cross-check with 300 transfers
  per second for 80 seconds, memory rose from 422 to 738 MiB with the default and stayed at 345 to 375 MiB with a cache of 10,000.
  The latency was the same.
- For a small machine set a smaller cache. The default stays, because a big state on disk was not measured here and may need it.
- In the last half hour memory still grew by about 25 MiB every 5 minutes. Whether that
  ends too, only a run of several days can show.

## Not measured

Separate machines, real network delays, more than four validators, days or weeks, other message types than transfers, hostile
load, and queries that need much work.
