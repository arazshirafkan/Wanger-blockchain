package app_test

import (
	"testing"

	abci "github.com/cometbft/cometbft/abci/types"
	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"
)

func charged(result *abci.ExecTxResult) bool {
	for _, e := range result.Events {
		for _, a := range e.Attributes {
			if e.Type == sdk.EventTypeTx && a.Key == sdk.AttributeKeyAccountSequence {
				return true
			}
		}
	}
	return false
}

// A block can contain a transaction that comes too early, because CometBFT lost the one before it. All clients decide with the event
// tx.acc_seq whether that is the end of it: without it the same bytes can still be executed.
func TestARefusedTransactionCanStillBeExecuted(t *testing.T) {
	c := newFixture(t, 1, 2).start(t)
	first, second := c.tx(0, nil, c.send(0, 1, 5)), c.tx(0, func(o *txOpts) { o.sequence++ }, c.send(0, 1, 7))
	before := c.balance(1)

	early := c.block(second)[0]
	require.EqualValues(t, 32, early.Code)
	require.False(t, charged(early))
	require.Equal(t, before, c.balance(1))

	for _, result := range c.block(first, second) {
		require.Zero(t, result.Code, result.Log)
		require.True(t, charged(result))
	}
	require.Equal(t, before+12, c.balance(1))
	for _, result := range c.block(first, second) { // and never again
		require.EqualValues(t, 32, result.Code)
	}
	require.Equal(t, before+12, c.balance(1))

	failed := c.block(c.tx(0, nil, c.send(0, 1, 1<<60)))[0]
	require.NotZero(t, failed.Code)
	require.True(t, charged(failed), "a failed message costs the fee")
}
