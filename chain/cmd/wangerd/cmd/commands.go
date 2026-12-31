package cmd

import (
	"errors"
	"fmt"
	"path/filepath"

	cmtcfg "github.com/cometbft/cometbft/config"
	dbm "github.com/cosmos/cosmos-db"
	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"cosmossdk.io/log/v2"
	confixcmd "cosmossdk.io/tools/confix/cmd"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/client/debug"
	"github.com/cosmos/cosmos-sdk/client/pruning"
	"github.com/cosmos/cosmos-sdk/client/rpc"
	"github.com/cosmos/cosmos-sdk/client/snapshot"
	"github.com/cosmos/cosmos-sdk/server"
	serverconfig "github.com/cosmos/cosmos-sdk/server/config"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authcmd "github.com/cosmos/cosmos-sdk/x/auth/client/cli"
	genutilcli "github.com/cosmos/cosmos-sdk/x/genutil/client/cli"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/storage"
)

// initCometBFTConfig returns the default values of config.toml.
func initCometBFTConfig() *cmtcfg.Config {
	return cmtcfg.DefaultConfig()
}

// initAppConfig returns the template and the default values of app.toml.
func initAppConfig() (string, any) {
	cfg := serverconfig.DefaultConfig()
	// A node refuses transactions that pay less than this. Validators may change it.
	cfg.MinGasPrices = DefaultMinGasPrice
	// The SDK default (0) lets one query use unlimited work.
	cfg.QueryGasLimit = 50_000_000
	// Places in the cache of each store. With the SDK default (781,250) a node without load grew by 180 MiB an hour, and nobody saw the end.
	// Only speed and memory depend on it: docs/operations/LOAD_TEST_REPORT.md.
	cfg.IAVLCacheSize = 100_000
	return serverconfig.DefaultConfigTemplate, *cfg
}

// DefaultMinGasPrice is the default mempool fee floor of a new node.
const DefaultMinGasPrice = "0.025" + app.BaseDenom

func initRootCmd(rootCmd *cobra.Command, tempApp *app.App) {
	basicManager := tempApp.BasicModuleManager
	sdk.GetConfig().Seal()

	rootCmd.AddCommand(
		genutilcli.InitCmd(basicManager, app.DefaultNodeHome),
		debug.Cmd(),
		confixcmd.ConfigCommand(),
		pruning.Cmd(newApp, app.DefaultNodeHome),
		snapshot.Cmd(newApp),
	)

	server.AddCommandsWithStartCmdOptions(rootCmd, app.DefaultNodeHome, newApp, appExport, server.StartCmdOptions{
		AddFlags: validateConfigOnStart,
		DBOpener: func(home string, backend dbm.BackendType) (dbm.DB, error) {
			return storage.Open("application", backend, filepath.Join(home, "data"))
		},
	})

	// add keybase, auxiliary RPC, query, genesis, and tx child commands
	rootCmd.AddCommand(
		server.StatusCommand(),
		genesisCommand(tempApp),
		queryCommand(),
		txCommand(),
		keysCommand(),
	)
}

// validateConfigOnStart makes "start" refuse a config.toml with invalid values.
// The SDK checks the file only when it creates it (server.interceptConfigs), so
// without this a node would run with, for example, a negative consensus timeout.
func validateConfigOnStart(start *cobra.Command) {
	next := start.PreRunE
	start.PreRunE = func(cmd *cobra.Command, args []string) error {
		if err := server.GetServerContextFromCmd(cmd).Config.ValidateBasic(); err != nil {
			return fmt.Errorf("invalid config.toml: %w", err)
		}
		if next != nil {
			return next(cmd, args)
		}
		return nil
	}
}

func genesisCommand(tempApp *app.App) *cobra.Command {
	cmd := genutilcli.Commands(tempApp.TxConfig(), tempApp.BasicModuleManager, app.DefaultNodeHome)
	cmd.AddCommand(applyNetworkCmd(), checkNetworkCmd(tempApp), buildGenesisCmd(tempApp), verifyGenesisCmd(tempApp))
	return cmd
}

func queryCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        "query",
		Aliases:                    []string{"q"},
		Short:                      "Querying subcommands",
		DisableFlagParsing:         false,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}

	cmd.AddCommand(
		rpc.WaitTxCmd(),
		server.QueryBlockCmd(),
		authcmd.QueryTxsByEventsCmd(),
		server.QueryBlocksCmd(),
		authcmd.QueryTxCmd(),
		server.QueryBlockResultsCmd(),
	)

	return cmd
}

func txCommand() *cobra.Command {
	cmd := &cobra.Command{
		Use:                        "tx",
		Short:                      "Transactions subcommands",
		DisableFlagParsing:         false,
		SuggestionsMinimumDistance: 2,
		RunE:                       client.ValidateCmd,
	}

	cmd.AddCommand(
		authcmd.GetSignCommand(),
		authcmd.GetSignBatchCommand(),
		authcmd.GetMultiSignCommand(),
		authcmd.GetMultiSignBatchCmd(),
		authcmd.GetValidateSignaturesCommand(),
		authcmd.GetBroadcastCommand(),
		authcmd.GetEncodeCommand(),
		authcmd.GetDecodeCommand(),
		authcmd.GetSimulateCmd(),
	)

	return cmd
}

// newApp creates the application
func newApp(
	logger log.Logger,
	db dbm.DB,
	appOpts servertypes.AppOptions,
) servertypes.Application {
	baseappOptions := server.DefaultBaseappOptions(appOpts)
	return app.New(
		logger, db, true,
		appOpts,
		baseappOptions...,
	)
}

// appExport creates a new app (optionally at a given height) and exports state.
func appExport(
	logger log.Logger,
	db dbm.DB,
	height int64,
	forZeroHeight bool,
	jailAllowedAddrs []string,
	appOpts servertypes.AppOptions,
	modulesToExport []string,
) (servertypes.ExportedApp, error) {
	viperAppOpts, ok := appOpts.(*viper.Viper)
	if !ok {
		return servertypes.ExportedApp{}, errors.New("appOpts is not viper.Viper")
	}

	// overwrite the FlagInvCheckPeriod
	viperAppOpts.Set(server.FlagInvCheckPeriod, 1)
	appOpts = viperAppOpts

	var wangerApp *app.App
	if height != -1 {
		wangerApp = app.New(logger, db, false, appOpts)

		if err := wangerApp.LoadHeight(height); err != nil {
			return servertypes.ExportedApp{}, err
		}
	} else {
		wangerApp = app.New(logger, db, true, appOpts)
	}

	return wangerApp.ExportAppStateAndValidators(forZeroHeight, jailAllowedAddrs, modulesToExport)
}
