# OpenPGP: GO-2026-5932

**Result: removed.** The unmaintained code is no longer compiled into any program or test of this repository, and the exception
in `scripts/check_vulnerabilities.py` is gone. The scan now accepts nothing.

## What it was

`golang.org/x/crypto/openpgp` is unmaintained and marked as unsafe by design. There is no fixed version, so an update
could not help. The first milestone accepted it as finding F3.

| Question | Answer |
|---|---|
| Who used it | Only `cosmos-sdk/crypto/armor.go`, and there only the sub-package `armor` (text around a block, not encryption) |
| When | `wangerd keys export`, `keys import`, `keys parse` of armored text: when a user moves a key as a file |
| Reachable from the network | No. No transaction, query or block gets there |
| Needed | Yes. Operators must be able to back up their keys, and existing files must stay readable |
| What protects the key in the file | The SDK's own encryption (argon2 and xchacha20-poly1305), which does not come from this package |

## Options

| Option | Decision |
|---|---|
| Keep the exception | No: a maintained replacement exists |
| Remove export and import | No: operators need them for backups |
| Fork the SDK | No: hard to keep up to date |
| Own parser | No: no home-made code in a security path |
| **`ProtonMail/go-crypto` v1.5.2** | **Yes.** Maintained, named by the vulnerability database as an alternative, same format |

`chain/third_party/openpgp` holds a module under the old import path. A `replace` line in `chain/go.mod` puts it in the place of the
old one, so the SDK stays unchanged. It has about 100 lines and passes the work to ProtonMail's package. It adds three checks that the
original had or that are missing: the checksum must fit, the end line must be there, the input is limited to 1 MiB. The expected
checksum comes from ProtonMail's encoder, not from own code.

## Evidence

| Check | Result |
|---|---|
| `make vuln` | 0 reachable, 0 accepted. A second check looks at the full list of compiled packages, tests included, and fails if the old code comes back |
| The same check with the `replace` line removed | Fails, as it must |
| Files written by the old version | Readable: fixtures in `chain/tests/keyfiles`, made with the original package. A private key file was also moved from the old program to the new one by hand |
| Damage | Every change of a single character in a public key file is refused |
| Hostile files | 16 cases: cut off, empty, oversized, wrong type, nested, wrong checksum and more |
| Fuzzing | `make test-fuzz`, in CI for 60 s; 197,007 inputs in 40 s locally, no crash |

## Found on the way

A crafted key file crashed `wangerd keys import` with a nil pointer: SDK v0.55.2 returns neither a key nor an error when the
encrypted part is too short. No key is at risk; the program just ends. `wangerd` now checks the file first, with a test. The
defect is in the SDK and was there before this change.

## What remains

- The `replace` line works only for builds from this repository. `go install` of the module from outside does not get it.
- At each SDK update, check whether the SDK has moved to a maintained package. Then delete the module and the line.
- `ProtonMail/go-crypto` is now a dependency that needs updates like any other.
