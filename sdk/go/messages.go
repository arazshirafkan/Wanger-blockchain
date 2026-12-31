package wanger

import (
	sdk "github.com/cosmos/cosmos-sdk/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	distrtypes "github.com/cosmos/cosmos-sdk/x/distribution/types"
	govv1 "github.com/cosmos/cosmos-sdk/x/gov/types/v1"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

// Any message of the chain can be sent. These are the common ones; amounts are in uwang.

func coin(amount int64) sdk.Coin { return sdk.NewInt64Coin(app.BaseDenom, amount) }

func Transfer(from, to string, amount int64) sdk.Msg {
	return &banktypes.MsgSend{FromAddress: from, ToAddress: to, Amount: sdk.Coins{coin(amount)}}
}

func Delegate(from, validator string, amount int64) sdk.Msg {
	return stakingtypes.NewMsgDelegate(from, validator, coin(amount))
}

func Undelegate(from, validator string, amount int64) sdk.Msg {
	return stakingtypes.NewMsgUndelegate(from, validator, coin(amount))
}

func Redelegate(from, source, target string, amount int64) sdk.Msg {
	return stakingtypes.NewMsgBeginRedelegate(from, source, target, coin(amount))
}

func WithdrawRewards(from, validator string) sdk.Msg {
	return distrtypes.NewMsgWithdrawDelegatorReward(from, validator)
}

func Vote(from string, proposal uint64, option govv1.VoteOption) sdk.Msg {
	return &govv1.MsgVote{Voter: from, ProposalId: proposal, Option: option}
}
