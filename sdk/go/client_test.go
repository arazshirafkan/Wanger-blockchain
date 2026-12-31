package wanger

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	sdk "github.com/cosmos/cosmos-sdk/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"
)

// The same phrase and address are in the tests of all SDKs.
const (
	words   = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
	address = "wanger18gk5z3dy7zv9ywe7synlrk58elz4hrneynz6f5"
)

func TestKeys(t *testing.T) {
	k, err := KeyFromMnemonic(words, 0)
	require.NoError(t, err)
	require.Equal(t, address, k.Address())
	require.NotContains(t, k.GoString()+k.String(), "private")
	_, err = KeyFromMnemonic(words+" about", 0)
	require.Error(t, err)
	fresh, err := NewMnemonic()
	require.NoError(t, err)
	require.Len(t, strings.Fields(fresh), 24)
}

func TestClassify(t *testing.T) {
	require.Equal(t, InsufficientFee, Classify("sdk", 13))
	require.Equal(t, SequenceMismatch, Classify("sdk", 32))
	require.Equal(t, Rejected, Classify("assets", 5))
}

func dial(t *testing.T) (*Client, Key, Key) {
	if os.Getenv("WANGER_GRPC") == "" {
		t.Skip("needs a network: make test-sdk")
	}
	c, err := Dial(t.Context(), Config{ChainID: os.Getenv("WANGER_CHAIN_ID"), Endpoint: os.Getenv("WANGER_GRPC"), Insecure: true})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, c.Close()) })
	return c, testKey(t, "alice"), testKey(t, "bob")
}

func testKey(t *testing.T, name string) Key {
	data, err := os.ReadFile(filepath.Join(os.Getenv("WANGER_HOME"), name+".mnemonic"))
	require.NoError(t, err)
	k, err := KeyFromMnemonic(strings.TrimSpace(string(data)), 0)
	require.NoError(t, err)
	return k
}

func TestNetwork(t *testing.T) {
	c, alice, bob := dial(t)
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()

	before, err := c.Balance(ctx, bob.Address())
	require.NoError(t, err)
	signed, err := c.Sign(ctx, alice, []sdk.Msg{Transfer(alice.Address(), bob.Address(), 1000)}, Options{Memo: "sdk"})
	require.NoError(t, err)
	none, err := c.Lookup(ctx, signed.Hash)
	require.NoError(t, err)
	require.Nil(t, none, "not found is no error and no success")
	for range 3 { // sending the same bytes again pays once
		require.NoError(t, c.Submit(ctx, signed))
	}
	result, err := c.Wait(ctx, signed)
	require.NoError(t, err)
	require.Equal(t, signed.Hash, result.Hash)
	require.Positive(t, result.Height)
	after, err := c.Balance(ctx, bob.Address())
	require.NoError(t, err)
	require.Equal(t, before.AddRaw(1000), after)

	validators, err := stakingtypes.NewQueryClient(c.Conn()).Validators(ctx, &stakingtypes.QueryValidatorsRequest{})
	require.NoError(t, err)
	_, err = c.Send(ctx, alice, []sdk.Msg{Delegate(alice.Address(), validators.Validators[0].OperatorAddress, 1_000_000)}, Options{})
	require.NoError(t, err)

	code := func(want Code, err error) {
		t.Helper()
		require.Equal(t, want, CodeOf(err), "%v", err)
	}
	send := func(amount int64, o Options) error {
		_, err := c.Send(ctx, alice, []sdk.Msg{Transfer(alice.Address(), bob.Address(), amount)}, o)
		return err
	}
	code(InsufficientFunds, send(1<<60, Options{}))
	code(InsufficientFee, send(1, Options{GasLimit: 200_000, Fee: 1}))
	code(FeeTooHigh, send(1, Options{Fee: 2_000_000}))
	code(Failed, send(1<<60, Options{GasLimit: 200_000})) // no simulation: it fails in the block and costs the fee
	fresh, err := NewMnemonic()
	require.NoError(t, err)
	poor, err := KeyFromMnemonic(fresh, 0)
	require.NoError(t, err)
	_, err = c.Send(ctx, poor, []sdk.Msg{Transfer(poor.Address(), bob.Address(), 1)}, Options{})
	code(InsufficientFunds, err)

	// Two transactions with one sequence: only one can win, and the client says so.
	first, err := c.Sign(ctx, alice, []sdk.Msg{Transfer(alice.Address(), bob.Address(), 1)}, Options{Lifetime: 8})
	require.NoError(t, err)
	second, err := c.Sign(ctx, alice, []sdk.Msg{Transfer(alice.Address(), bob.Address(), 2)}, Options{Lifetime: 8})
	require.NoError(t, err)
	require.NoError(t, c.Submit(ctx, first))
	_, err = c.Wait(ctx, first)
	require.NoError(t, err)
	code(SequenceMismatch, c.Submit(ctx, second))
	_, err = c.Wait(ctx, second)
	code(Replaced, err)
	// Never sent: after the timeout height nobody can commit it any more.
	third, err := c.Sign(ctx, alice, []sdk.Msg{Transfer(alice.Address(), bob.Address(), 3)}, Options{Lifetime: 1})
	require.NoError(t, err)
	time.Sleep(3 * time.Second)
	_, err = c.Wait(ctx, third)
	code(Expired, err)
	fourth, err := c.Sign(ctx, alice, []sdk.Msg{Transfer(alice.Address(), bob.Address(), 4)}, Options{})
	require.NoError(t, err)
	short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	_, err = c.Wait(short, fourth)
	code(Uncertain, err)
}

func TestWrongNode(t *testing.T) {
	dial(t)
	_, err := Dial(t.Context(), Config{ChainID: "wanger-local-1", Endpoint: os.Getenv("WANGER_GRPC"), Insecure: true})
	require.Equal(t, WrongChain, CodeOf(err))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	_, err = Dial(ctx, Config{ChainID: "wanger-local-1", Endpoint: "127.0.0.1:1", Insecure: true})
	require.Equal(t, Unavailable, CodeOf(err))
}
