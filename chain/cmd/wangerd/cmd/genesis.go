package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/server"
	"github.com/cosmos/cosmos-sdk/version"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
	"github.com/arazshirafkan/Wanger-blockchain/chain/networks"
)

func applyNetworkCmd() *cobra.Command {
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

func buildGenesisCmd(tempApp *app.App) *cobra.Command {
	var accounts, gentxs, start, output string
	cmd := &cobra.Command{
		Use:   "build [network]",
		Short: "Make a genesis file from a list of accounts and the genesis transactions of the validators",
		Long:  "Make a genesis file. The same inputs always give the same bytes, so every operator can build the file and compare.\nIt also starts the chain in memory, which checks all signatures, and writes a manifest next to the file.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			profile, err := networks.Get(args[0])
			if err != nil {
				return err
			}
			when, err := time.Parse(time.RFC3339, start)
			if err != nil {
				return err
			}
			list, err := os.Open(accounts) // #nosec G304 -- the operator names the file
			if err != nil {
				return err
			}
			defer func() { _ = list.Close() }()
			allocations, err := networks.ReadAllocations(list)
			if err != nil {
				return err
			}
			files, err := filepath.Glob(filepath.Join(gentxs, "*.json"))
			if err != nil {
				return err
			}
			var txs []json.RawMessage
			for _, path := range files {
				tx, err := os.ReadFile(path) // #nosec G304 -- the operator names the directory
				if err != nil {
					return err
				}
				txs = append(txs, tx)
			}
			file, err := profile.Build(tempApp, when, allocations, txs)
			if err != nil {
				return err
			}
			if err := os.WriteFile(output, file, 0o644); err != nil { // #nosec G306 G703 -- a public file where the operator wants it
				return err
			}
			return writeManifest(cmd, tempApp, profile, file, output+".manifest.json")
		},
	}
	cmd.Flags().StringVar(&accounts, "accounts", "", "file with lines address,uwang,purpose")
	cmd.Flags().StringVar(&gentxs, "gentxs", "", "directory with one signed genesis transaction for each validator")
	cmd.Flags().StringVar(&start, "time", "", "start of the network, such as 2027-03-01T12:00:00Z")
	cmd.Flags().StringVar(&output, "output", "genesis.json", "file to write")
	for _, name := range []string{"accounts", "gentxs", "time"} {
		_ = cmd.MarkFlagRequired(name)
	}
	return cmd
}

func writeManifest(cmd *cobra.Command, tempApp *app.App, profile networks.Profile, genesis []byte, path string) error {
	info := version.NewInfo()
	manifest, err := profile.Describe(tempApp, genesis, info.Version, info.GitCommit)
	if err != nil {
		return err
	}
	out, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}
	out = append(out, '\n')
	if err := os.WriteFile(path, out, 0o644); err != nil { // #nosec G306 G703 -- a public file where the operator wants it
		return err
	}
	_, err = cmd.OutOrStdout().Write(out)
	return err
}

func verifyGenesisCmd(tempApp *app.App) *cobra.Command {
	return &cobra.Command{
		Use:   "verify [genesis.json] [manifest.json]",
		Short: "Check a published genesis file against its manifest",
		Long:  "Check a published genesis file against its manifest: hash, parameters, signatures and a trial start.\nIt does not tell who wrote the manifest: verify its signature first (docs/protocol/GENESIS_SPEC.md).",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			file, err := os.ReadFile(args[0])
			if err != nil {
				return err
			}
			text, err := os.ReadFile(args[1])
			if err != nil {
				return err
			}
			var want networks.Manifest
			if err := json.Unmarshal(text, &want); err != nil {
				return err
			}
			profile, err := networks.Get(want.Network)
			if err != nil {
				return err
			}
			got, err := profile.Describe(tempApp, file, want.Software, want.Commit)
			if err != nil {
				return err
			}
			if got != want {
				return fmt.Errorf("the genesis file does not fit the manifest:\n  file     %+v\n  manifest %+v", got, want)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "ok: %s, %d validators, %s\n", got.ChainID, got.Validators, got.GenesisSHA256)
			return err
		},
	}
}
