package app

import (
	"context"
	"fmt"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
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

// Upgrades lists the upgrades this binary can carry out. It is empty because no
// release has changed state yet; docs/governance/UPGRADE_POLICY.md has the steps.
var Upgrades []Upgrade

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

// RegisterUpgradeHandlers makes the binary able to run the listed upgrades.
func (app *App) RegisterUpgradeHandlers() {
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
