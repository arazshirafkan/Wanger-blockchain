package app

import (
	"context"
	"fmt"

	ratelimittypes "github.com/cosmos/ibc-go/v11/modules/apps/rate-limiting/types"
	ibctransfertypes "github.com/cosmos/ibc-go/v11/modules/apps/transfer/types"
	ibcclienttypes "github.com/cosmos/ibc-go/v11/modules/core/02-client/types"
	ibcexported "github.com/cosmos/ibc-go/v11/modules/core/exported"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"

	assetstypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/assets/types"
	feestypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/fees/types"
	identitytypes "github.com/arazshirafkan/Wanger-blockchain/chain/x/identity/types"
)

// Upgrade is one coordinated, governance-approved software upgrade.
type Upgrade struct {
	// Name must equal the plan name in the governance proposal.
	Name string
	// Stores lists the module stores the release adds, renames or deletes.
	Stores storetypes.StoreUpgrades
	// Migrate changes state that the module migrations do not cover. It may be nil.
	Migrate func(ctx sdk.Context, app *App) error
}

// Upgrades lists the upgrades this binary can carry out; docs/governance/UPGRADE_POLICY.md has the steps.
var Upgrades = []Upgrade{{
	// v2 brings the fee policy, identity, assets and IBC to networks that started with the first version.
	Name: "v2",
	Stores: storetypes.StoreUpgrades{Added: []string{
		feestypes.StoreKey, identitytypes.StoreKey, assetstypes.StoreKey,
		ibcexported.StoreKey, ibctransfertypes.StoreKey, ratelimittypes.StoreKey,
	}},
	Migrate: func(ctx sdk.Context, app *App) error {
		app.IBCKeeper.ClientKeeper.SetParams(ctx, IBCClientParams())
		// Transfers to other chains need a vote of their own.
		app.TransferKeeper.SetParams(ctx, ibctransfertypes.NewParams(false, false))
		return nil
	},
}}

// IBCClientParams allows only the light client for CometBFT chains.
func IBCClientParams() ibcclienttypes.Params { return ibcclienttypes.NewParams(ibcexported.Tendermint) }

// addUpgradeStores creates keys for stores that an upgrade adds and that no module of New has claimed.
func addUpgradeStores(keys map[string]*storetypes.KVStoreKey) {
	for _, u := range Upgrades {
		for _, name := range u.Stores.Added {
			if keys[name] == nil {
				keys[name] = storetypes.NewKVStoreKey(name)
			}
		}
	}
}

// RegisterUpgradeHandlers makes the binary able to run the listed upgrades. An app without a home is no node: programs that only
// need the codecs must not read or create files where they happen to run.
func (app *App) RegisterUpgradeHandlers(home string) {
	for _, u := range Upgrades {
		app.UpgradeKeeper.SetUpgradeHandler(u.Name,
			func(ctx context.Context, _ upgradetypes.Plan, from module.VersionMap) (module.VersionMap, error) {
				to, err := app.ModuleManager.RunMigrations(ctx, app.Configurator(), from)
				if err != nil || u.Migrate == nil {
					return to, err
				}
				return to, u.Migrate(sdk.UnwrapSDKContext(ctx), app)
			})
	}

	if home == "" {
		return
	}
	info, err := app.UpgradeKeeper.ReadUpgradeInfoFromDisk()
	if err != nil {
		panic(fmt.Errorf("read upgrade info: %w", err))
	}
	for _, u := range Upgrades {
		if u.Name == info.Name && !app.UpgradeKeeper.IsSkipHeight(info.Height) {
			app.SetStoreLoader(upgradetypes.UpgradeStoreLoader(info.Height, &u.Stores))
		}
	}
}
