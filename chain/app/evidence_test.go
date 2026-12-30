package app_test

import (
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/stretchr/testify/require"

	sdkmath "cosmossdk.io/math"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

// TestDoubleSigningIsPunished reports a double signature the way CometBFT does.
func TestDoubleSigningIsPunished(t *testing.T) {
	c := newFixture(t, 4, 1).start(t)
	offender := c.valSet.Validators[2]
	addr := sdk.ConsAddress(offender.Address)
	before, err := c.app.StakingKeeper.ValidatorByConsAddr(c.ctx(), addr)
	require.NoError(t, err)
	supply := c.supply()

	_, err = c.app.FinalizeBlock(&abci.RequestFinalizeBlock{
		Height: c.app.LastBlockHeight() + 1, Time: c.now.Add(1), Hash: c.app.LastCommitID().Hash,
		NextValidatorsHash: c.valSet.Hash(), ProposerAddress: c.valSet.Validators[0].Address, DecidedLastCommit: c.lastCommit(),
		Misbehavior: []abci.Misbehavior{{
			Type: abci.MisbehaviorType_DUPLICATE_VOTE, Validator: abci.Validator{Address: offender.Address, Power: 1},
			Height: c.app.LastBlockHeight(), Time: c.now, TotalVotingPower: 4,
		}},
	})
	require.NoError(t, err)
	_, err = c.app.Commit()
	require.NoError(t, err)

	after, err := c.app.StakingKeeper.ValidatorByConsAddr(c.ctx(), addr)
	require.NoError(t, err)
	require.True(t, after.IsJailed())
	require.True(t, c.app.SlashingKeeper.IsTombstoned(c.ctx(), addr), "a double signer can never return")
	params, err := c.app.SlashingKeeper.GetParams(c.ctx())
	require.NoError(t, err)
	slashed := params.SlashFractionDoubleSign.MulInt(before.GetTokens()).TruncateInt()
	require.True(t, slashed.GT(sdkmath.ZeroInt()))
	require.Equal(t, before.GetTokens().Sub(slashed), after.GetTokens())
	require.Equal(t, supply.Sub(slashed), c.supply(), "slashed stake is burned")
}
