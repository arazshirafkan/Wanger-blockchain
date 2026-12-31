// Package keeper stores the fee policy and applies it to transactions.
package keeper

import (
	"context"

	"cosmossdk.io/collections"
	"cosmossdk.io/core/store"
	errorsmod "cosmossdk.io/errors"
	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/codec"
	sdk "github.com/cosmos/cosmos-sdk/types"
	sdkerrors "github.com/cosmos/cosmos-sdk/types/errors"
	govtypes "github.com/cosmos/cosmos-sdk/x/gov/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
)

type Keeper struct {
	authority string
	Schema    collections.Schema
	Params    collections.Item[types.Params]
}

// NewKeeper creates the keeper. authority is the only address that may change the policy.
func NewKeeper(cdc codec.BinaryCodec, service store.KVStoreService, authority string) Keeper {
	sb := collections.NewSchemaBuilder(service)
	k := Keeper{authority: authority, Params: collections.NewItem(sb, collections.NewPrefix(0), "params", codec.CollValue[types.Params](cdc))}
	var err error
	if k.Schema, err = sb.Build(); err != nil {
		panic(err)
	}
	return k
}

func (k Keeper) InitGenesis(ctx context.Context, g *types.GenesisState) error {
	return k.Params.Set(ctx, g.Params)
}

func (k Keeper) ExportGenesis(ctx context.Context) (*types.GenesisState, error) {
	params, err := k.Params.Get(ctx)
	return &types.GenesisState{Params: params}, err
}

// priorityScale keeps the differences between small gas prices in the integer priority.
const priorityScale = 1_000_000

// CheckFee is an ante.TxFeeChecker. It runs in every mode, also when a block is
// executed, so a transaction below the floor fails on every node alike. A node
// may ask for more before it takes a transaction into its own mempool.
func (k Keeper) CheckFee(ctx sdk.Context, tx sdk.Tx) (sdk.Coins, int64, error) {
	feeTx, ok := tx.(sdk.FeeTx)
	if !ok {
		return nil, 0, errorsmod.Wrap(sdkerrors.ErrTxDecode, "the transaction has no fee")
	}
	fee, gas := feeTx.GetFee(), feeTx.GetGas()
	if ctx.BlockHeight() == 0 { // the genesis transactions of the first validators
		return fee, 0, nil
	}
	params, err := k.Params.Get(ctx)
	if err != nil {
		return nil, 0, err
	}
	denom := params.MinGasPrice.Denom
	for _, coin := range fee {
		if coin.Denom != denom {
			return nil, 0, errorsmod.Wrapf(sdkerrors.ErrInsufficientFee, "fees are paid in %s, not in %s", denom, coin.Denom)
		}
	}
	if ctx.IsCheckTx() {
		if local := ctx.MinGasPrices().AmountOf(denom); local.GT(params.MinGasPrice.Amount) {
			params.MinGasPrice.Amount = local
		}
	}
	paid := fee.AmountOf(denom)
	if required := params.Required(gas); paid.LT(required.Amount) {
		return nil, 0, errorsmod.Wrapf(sdkerrors.ErrInsufficientFee, "got: %s%s required: %s", paid, denom, required)
	}

	var priority int64
	if gas > 0 {
		if p := paid.MulRaw(priorityScale).Quo(sdkmath.NewIntFromUint64(gas)); p.IsInt64() {
			priority = p.Int64()
		} else {
			priority = 1<<63 - 1
		}
	}
	return fee, priority, nil
}

type msgServer struct{ Keeper }

func NewMsgServer(k Keeper) types.MsgServer { return msgServer{k} }

func (s msgServer) UpdateParams(ctx context.Context, msg *types.MsgUpdateParams) (*types.MsgUpdateParamsResponse, error) {
	if msg.Authority != s.authority {
		return nil, errorsmod.Wrapf(govtypes.ErrInvalidSigner, "expected %s, got %s", s.authority, msg.Authority)
	}
	if err := msg.Params.Validate(); err != nil {
		return nil, sdkerrors.ErrInvalidRequest.Wrap(err.Error())
	}
	return &types.MsgUpdateParamsResponse{}, s.Params.Set(ctx, msg.Params)
}

type queryServer struct{ k Keeper }

func NewQueryServer(k Keeper) types.QueryServer { return queryServer{k} }

func (s queryServer) Params(ctx context.Context, _ *types.QueryParamsRequest) (*types.QueryParamsResponse, error) {
	params, err := s.k.Params.Get(ctx)
	return &types.QueryParamsResponse{Params: params}, err
}
