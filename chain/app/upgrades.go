package app

import (
	"context"
	"fmt"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/types/module"
	upgradetypes "github.com/cosmos/cosmos-sdk/x/upgrade/types"
)

// Upgrade is one coordinated, governance-approved software upgrade.
type Upgrade struct {
	// Name must equal the plan name in the governance proposal.
	Name string
	// Stores lists the module stores the release adds, renames or deletes.
	Stores storetypes.StoreUpgrades
}

// Upgrades lists the upgrades this binary can carry out. It is empty because no
// release has changed state yet; docs/governance/UPGRADE_POLICY.md has the steps.
var Upgrades []Upgrade

// RegisterUpgradeHandlers makes the binary able to run the listed upgrades.
func (app *App) RegisterUpgradeHandlers() {
	for _, u := range Upgrades {
		app.UpgradeKeeper.SetUpgradeHandler(u.Name,
			func(ctx context.Context, _ upgradetypes.Plan, from module.VersionMap) (module.VersionMap, error) {
				return app.ModuleManager.RunMigrations(ctx, app.Configurator(), from)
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
