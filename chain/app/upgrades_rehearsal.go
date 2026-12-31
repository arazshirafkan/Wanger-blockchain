//go:build rehearsal

package app

import (
	"errors"
	"fmt"
	"strings"

	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
)

// This file is only in binaries built with the tag "rehearsal". It is the
// second version of the software in the upgrade rehearsal: it adds a store and
// writes the token supply into it, so that a test can see that both the store
// loader and the migration ran. No release contains it.

const (
	RehearsalUpgrade = "rehearsal-v2"
	rehearsalStore   = "rehearsal"
)

// rehearsalDefect makes the migration fail. The linker sets it for the failed-upgrade rehearsal.
var rehearsalDefect string

func init() {
	Upgrades = append(Upgrades, Upgrade{
		Name:   RehearsalUpgrade,
		Stores: storetypes.StoreUpgrades{Added: []string{rehearsalStore}},
		Migrate: func(ctx sdk.Context, app *App) error {
			if id := ctx.ChainID(); !strings.HasPrefix(id, "wanger-local-") && !strings.HasPrefix(id, "wanger-integration-") {
				return fmt.Errorf("a rehearsal binary must not run on chain %q", id)
			}
			// The defect shows after the first write, so a rehearsal also proves that nothing of it is kept.
			store := ctx.KVStore(app.keys[rehearsalStore])
			store.Set([]byte("supply"), []byte(app.BankKeeper.GetSupply(ctx, BaseDenom).String()))
			if rehearsalDefect != "" {
				return errors.New("rehearsal: the migration is defective on purpose")
			}
			return nil
		},
	})
}
