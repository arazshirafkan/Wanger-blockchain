// Package networks holds the parameters of each Wanger network.
//
// A profile is the single source of the values in a genesis file that are not
// accounts or validators. All values are engineering defaults for test networks
// and none of them is an approved economic decision.
package networks

import (
	"errors"
	"fmt"
	"sort"
	"time"
)

// ErrMainnetNotApproved is returned for every request that concerns mainnet.
var ErrMainnetNotApproved = errors.New("no mainnet profile exists: mainnet parameters need an independent audit, legal review and explicit approval (docs/deployment/PRODUCTION_READINESS.md)")

// Profile describes one network.
type Profile struct {
	Name    string
	ChainID string
	// Public networks have users who do not know each other. Keys that were ever published must not own anything there.
	Public bool

	// Consensus parameters.
	MaxBlockBytes int64
	MaxBlockGas   int64

	// Staking. Evidence stays valid for as long as stake can be slashed, so the
	// evidence age is derived from UnbondingTime and EvidenceBlocks.
	UnbondingTime  time.Duration
	EvidenceBlocks int64
	MaxValidators  uint32
	// MinCommission is a decimal such as "0.05".
	MinCommission string

	// Slashing.
	SignedBlocksWindow int64
	MinSignedPerWindow string
	DowntimeJail       time.Duration
	SlashDoubleSign    string
	SlashDowntime      string

	// Governance.
	DepositPeriod         time.Duration
	VotingPeriod          time.Duration
	ExpeditedVotingPeriod time.Duration
	// MinDeposit and ExpeditedMinDeposit are in the base denomination.
	MinDeposit          int64
	ExpeditedMinDeposit int64

	// MinGasPrice is the lowest fee per unit of gas that validators accept in a block, as a decimal of the base denomination.
	MinGasPrice string
	// IBCTransfers allows token transfers to and from other chains.
	IBCTransfers bool
}

const wang = 1_000_000 // base units in one display unit

var profiles = map[string]Profile{
	// local: for people at a keyboard. Everything that normally takes days takes a minute or two.
	"local": {
		Name: "local", ChainID: "wanger-local-1",
		MaxBlockBytes: 1 << 20, MaxBlockGas: 40_000_000,
		UnbondingTime: 2 * time.Minute, EvidenceBlocks: 120, MaxValidators: 20, MinCommission: "0.05",
		SignedBlocksWindow: 50, MinSignedPerWindow: "0.5", DowntimeJail: time.Minute,
		SlashDoubleSign: "0.05", SlashDowntime: "0.0001",
		DepositPeriod: time.Minute, VotingPeriod: time.Minute, ExpeditedVotingPeriod: 30 * time.Second,
		MinDeposit: 10 * wang, ExpeditedMinDeposit: 50 * wang,
		MinGasPrice: "0.025", IBCTransfers: true,
	},
	// integration: for automated tests. Short enough to watch voting and unbonding in a test
	// run; the SDK does not accept a jail time under one minute.
	"integration": {
		Name: "integration", ChainID: "wanger-integration-1",
		MaxBlockBytes: 1 << 20, MaxBlockGas: 40_000_000,
		UnbondingTime: 30 * time.Second, EvidenceBlocks: 60, MaxValidators: 10, MinCommission: "0.05",
		SignedBlocksWindow: 20, MinSignedPerWindow: "0.5", DowntimeJail: time.Minute,
		SlashDoubleSign: "0.05", SlashDowntime: "0.0001",
		DepositPeriod: 20 * time.Second, VotingPeriod: 15 * time.Second, ExpeditedVotingPeriod: 8 * time.Second,
		MinDeposit: 10 * wang, ExpeditedMinDeposit: 50 * wang,
		MinGasPrice: "0.025", IBCTransfers: true,
	},
	// testnet: proposal for a public testnet, with timings like a real network. Not launched.
	"testnet": {
		Name: "testnet", ChainID: "wanger-testnet-1", Public: true,
		MaxBlockBytes: 1 << 20, MaxBlockGas: 40_000_000,
		UnbondingTime: 21 * 24 * time.Hour, EvidenceBlocks: 1_209_600, MaxValidators: 100, MinCommission: "0.05",
		SignedBlocksWindow: 10_000, MinSignedPerWindow: "0.5", DowntimeJail: 10 * time.Minute,
		SlashDoubleSign: "0.05", SlashDowntime: "0.0001",
		DepositPeriod: 2 * 24 * time.Hour, VotingPeriod: 2 * 24 * time.Hour, ExpeditedVotingPeriod: 24 * time.Hour,
		MinDeposit: 100 * wang, ExpeditedMinDeposit: 500 * wang,
		// Transfers to other chains need a vote first.
		MinGasPrice: "0.025", IBCTransfers: false,
	},
}

// Names returns the names of the available profiles.
func Names() []string {
	names := make([]string, 0, len(profiles))
	for name := range profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Get returns a profile by name.
func Get(name string) (Profile, error) {
	if name == "mainnet" || name == "production" {
		return Profile{}, ErrMainnetNotApproved
	}
	p, ok := profiles[name]
	if !ok {
		return Profile{}, fmt.Errorf("unknown network %q, available: %v", name, Names())
	}
	return p, nil
}
