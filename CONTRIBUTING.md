# Contributing

1. Work on a branch and open a pull request. Nothing is pushed to or merged into `main` without review.
2. `make verify` must pass. Say in the pull request what you ran and what it printed.
3. A change in `chain/app` needs a test. State code must not read the clock, random numbers, the network or the order of a
   Go map.
4. Does the change give another state hash for the same blocks? Say so in the title: it needs an on-chain upgrade.
5. Use the module of the SDK if there is one. A new dependency or a design choice needs an entry in
   `docs/architecture/ARCHITECTURE_DECISIONS.md`.
6. Never commit keys, `.env` files or node data. Never skip a failing test to get a green build.
7. Documentation describes what exists. Mark the rest as planned.
