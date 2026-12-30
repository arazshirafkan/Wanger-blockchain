package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/server"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/networks"
)

func applyNetworkCmd(_ *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "apply-network [name]",
		Short: "Write the parameters of a Wanger network into the genesis file",
		Long: "Write the parameters of a Wanger network (" + strings.Join(networks.Names(), ", ") + ") into the genesis file.\n" +
			"Run it after init and before adding genesis transactions. The chain id must already be the one of the network.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile, err := networks.Get(args[0])
			if err != nil {
				return err
			}
			path := server.GetServerContextFromCmd(cmd).Config.GenesisFile()
			doc, err := genutiltypes.AppGenesisFromFile(path)
			if err != nil {
				return err
			}
			if err := profile.Apply(client.GetClientContextFromCmd(cmd).Codec, doc); err != nil {
				return err
			}
			return doc.SaveAs(path)
		},
	}
}

func checkNetworkCmd(tempApp *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "check-network [name]",
		Short: "Check that the genesis file is valid and matches a Wanger network",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile, err := networks.Get(args[0])
			if err != nil {
				return err
			}
			doc, err := genutiltypes.AppGenesisFromFile(server.GetServerContextFromCmd(cmd).Config.GenesisFile())
			if err != nil {
				return err
			}
			report, err := profile.Check(tempApp.AppCodec(), tempApp.TxConfig(), tempApp.BasicModuleManager, doc)
			if err != nil {
				return err
			}
			out, err := json.Marshal(report)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), string(out))
			return err
		},
	}
}
