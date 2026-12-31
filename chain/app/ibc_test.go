package app_test

import (
	"encoding/json"
	"testing"

	dbm "github.com/cosmos/cosmos-db"
	ratelimittypes "github.com/cosmos/ibc-go/v11/modules/apps/rate-limiting/types"
	transfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	clienttypes "github.com/cosmos/ibc-go/v11/modules/core/02-client/types"
	channeltypes "github.com/cosmos/ibc-go/v11/modules/core/04-channel/types"
	ibckeeper "github.com/cosmos/ibc-go/v11/modules/core/keeper"
	ibctesting "github.com/cosmos/ibc-go/v11/testing"
	"github.com/stretchr/testify/require"

	"cosmossdk.io/log/v2"
	sdkmath "cosmossdk.io/math"

	"github.com/cosmos/cosmos-sdk/baseapp"
	"github.com/cosmos/cosmos-sdk/client"
	simtestutil "github.com/cosmos/cosmos-sdk/testutil/sims"
	sdk "github.com/cosmos/cosmos-sdk/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	feestypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
)

// ibcApp gives the test framework of ibc-go access to the App.
type ibcApp struct{ *app.App }

func (a ibcApp) GetBaseApp() *baseapp.BaseApp    { return a.BaseApp }
func (a ibcApp) GetIBCKeeper() *ibckeeper.Keeper { return a.IBCKeeper }
func (a ibcApp) GetTxConfig() client.TxConfig    { return a.TxConfig() }

func newIBCApp() (ibctesting.TestingApp, map[string]json.RawMessage) {
	a := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, simtestutil.EmptyAppOptions{})
	state := a.DefaultGenesis()
	fees := feestypes.DefaultGenesis()
	fees.Params.MinGasPrice.Amount = sdkmath.LegacyZeroDec() // the framework pays no fees
	state[feestypes.ModuleName] = a.AppCodec().MustMarshalJSON(fees)
	return ibcApp{a}, state
}

func ibcPath(t *testing.T) (*ibctesting.Coordinator, *ibctesting.Path) {
	t.Helper()
	coordinator := ibctesting.NewCustomAppCoordinator(t, 2, newIBCApp)
	path := ibctesting.NewTransferPath(coordinator.GetChain(ibctesting.GetChainID(1)), coordinator.GetChain(ibctesting.GetChainID(2)))
	path.Setup()
	return coordinator, path
}

func appOf(chain *ibctesting.TestChain) *app.App { return chain.App.(ibcApp).App }

func ibcBalance(chain *ibctesting.TestChain, denom string) sdkmath.Int {
	return appOf(chain).BankKeeper.GetBalance(chain.GetContext(), chain.SenderAccount.GetAddress(), denom).Amount
}

func sendIBC(t *testing.T, from, to *ibctesting.Endpoint, coin sdk.Coin, timeout uint64) channeltypes.Packet {
	t.Helper()
	res, err := from.Chain.SendMsgs(transfertypes.NewMsgTransfer(from.ChannelConfig.PortID, from.ChannelID, coin,
		from.Chain.SenderAccount.GetAddress().String(), to.Chain.SenderAccount.GetAddress().String(), clienttypes.ZeroHeight(), timeout, ""))
	require.NoError(t, err)
	packet, err := ibctesting.ParseV1PacketFromEvents(res.Events)
	require.NoError(t, err)
	return packet
}

func TestIBCTransferThereAndBack(t *testing.T) {
	_, path := ibcPath(t)
	a, b := path.EndpointA, path.EndpointB
	start, supply := ibcBalance(a.Chain, app.BaseDenom), appOf(b.Chain).BankKeeper.GetSupply(b.Chain.GetContext(), app.BaseDenom)
	hour := uint64(a.Chain.GetContext().BlockTime().UnixNano()) + 3_600_000_000_000

	packet := sendIBC(t, a, b, sdk.NewInt64Coin(app.BaseDenom, 1000), hour)
	// Two relayers deliver the same packet. The second delivery has no effect.
	require.NoError(t, b.UpdateClient())
	require.NoError(t, b.RecvPacket(packet))
	require.NoError(t, b.UpdateClient())
	require.NoError(t, b.RecvPacket(packet))
	voucher := transfertypes.NewDenom(app.BaseDenom, transfertypes.NewHop(b.ChannelConfig.PortID, b.ChannelID)).IBCDenom()
	require.Equal(t, int64(1000), ibcBalance(b.Chain, voucher).Int64())
	require.Equal(t, supply, appOf(b.Chain).BankKeeper.GetSupply(b.Chain.GetContext(), app.BaseDenom), "vouchers do not change the native supply")

	back := sendIBC(t, b, a, sdk.NewInt64Coin(voucher, 1000), hour)
	require.NoError(t, path.RelayPacket(back))
	require.True(t, ibcBalance(b.Chain, voucher).IsZero())
	require.Equal(t, start, ibcBalance(a.Chain, app.BaseDenom))
}

func TestIBCTimeoutReturnsTheTokens(t *testing.T) {
	coordinator, path := ibcPath(t)
	a, b := path.EndpointA, path.EndpointB
	start := ibcBalance(a.Chain, app.BaseDenom)
	packet := sendIBC(t, a, b, sdk.NewInt64Coin(app.BaseDenom, 1000), uint64(b.Chain.GetContext().BlockTime().UnixNano())+60_000_000_000)
	require.Equal(t, int64(1000), start.Sub(ibcBalance(a.Chain, app.BaseDenom)).Int64())
	coordinator.IncrementTimeBy(2 * 60_000_000_000)
	coordinator.CommitBlock(a.Chain, b.Chain)
	require.NoError(t, a.UpdateClient())
	require.Error(t, b.RecvPacket(packet), "too late")
	require.NoError(t, a.TimeoutPacket(packet))
	require.Equal(t, start, ibcBalance(a.Chain, app.BaseDenom))
}

// A failed delivery on the other side gives the tokens back as well.
func TestIBCSwitchedOffByTheReceiver(t *testing.T) {
	_, path := ibcPath(t)
	a, b := path.EndpointA, path.EndpointB
	appOf(b.Chain).TransferKeeper.SetParams(b.Chain.GetContext(), transfertypes.NewParams(false, false))
	start := ibcBalance(a.Chain, app.BaseDenom)
	hour := uint64(a.Chain.GetContext().BlockTime().UnixNano()) + 3_600_000_000_000
	packet := sendIBC(t, a, b, sdk.NewInt64Coin(app.BaseDenom, 1000), hour)
	require.NoError(t, path.RelayPacket(packet))
	require.Equal(t, start, ibcBalance(a.Chain, app.BaseDenom))
	_, err := b.Chain.SendMsgs(transfertypes.NewMsgTransfer(b.ChannelConfig.PortID, b.ChannelID, sdk.NewInt64Coin(app.BaseDenom, 1),
		b.Chain.SenderAccount.GetAddress().String(), a.Chain.SenderAccount.GetAddress().String(), clienttypes.ZeroHeight(), hour, ""))
	require.ErrorContains(t, err, "disabled")
}

func TestIBCQuota(t *testing.T) {
	_, path := ibcPath(t)
	a, b := path.EndpointA, path.EndpointB
	keeper, ctx := appOf(a.Chain).RateLimitKeeper, a.Chain.GetContext()
	require.NoError(t, keeper.AddRateLimit(ctx, &ratelimittypes.MsgAddRateLimit{
		Denom: app.BaseDenom, ChannelOrClientId: a.ChannelID, MaxPercentSend: sdkmath.NewInt(1), MaxPercentRecv: sdkmath.NewInt(1), DurationHours: 24,
	}))
	supply := appOf(a.Chain).BankKeeper.GetSupply(ctx, app.BaseDenom).Amount
	hour := uint64(ctx.BlockTime().UnixNano()) + 3_600_000_000_000
	sendIBC(t, a, b, sdk.NewCoin(app.BaseDenom, supply.QuoRaw(200)), hour)
	_, err := a.Chain.SendMsgs(transfertypes.NewMsgTransfer(a.ChannelConfig.PortID, a.ChannelID, sdk.NewCoin(app.BaseDenom, supply.QuoRaw(100)),
		a.Chain.SenderAccount.GetAddress().String(), b.Chain.SenderAccount.GetAddress().String(), clienttypes.ZeroHeight(), hour, ""))
	require.ErrorContains(t, err, "quota")
}

func TestIBCAllowsOnlyTheTendermintClient(t *testing.T) {
	params := app.IBCClientParams()
	require.NoError(t, params.Validate())
	require.True(t, params.IsAllowedClient("07-tendermint"))
	for _, name := range []string{"06-solomachine", "08-wasm", "09-localhost", "attestations"} {
		require.False(t, params.IsAllowedClient(name))
	}
}
