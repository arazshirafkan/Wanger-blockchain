package networks

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"time"

	abci "github.com/cometbft/cometbft/abci/types"
	dbm "github.com/cosmos/cosmos-db"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/baseapp"
	sdk "github.com/cosmos/cosmos-sdk/types"
	authtypes "github.com/cosmos/cosmos-sdk/x/auth/types"
	banktypes "github.com/cosmos/cosmos-sdk/x/bank/types"
	genutiltypes "github.com/cosmos/cosmos-sdk/x/genutil/types"
	stakingtypes "github.com/cosmos/cosmos-sdk/x/staking/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

// Allocation gives tokens to an account in the first block.
type Allocation struct {
	Address string
	Amount  int64
	// Purpose is for the readers of the list. It is not in the genesis file.
	Purpose string
}

// ReadAllocations reads lines "address,amount in uwang,purpose". The first line is a heading.
func ReadAllocations(r io.Reader) ([]Allocation, error) {
	reader := csv.NewReader(r)
	reader.FieldsPerRecord = 3
	reader.Comment = '#'
	rows, err := reader.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) < 2 || !slices.Equal(rows[0], []string{"address", "uwang", "purpose"}) {
		return nil, errors.New(`the list of allocations must begin with the line "address,uwang,purpose"`)
	}
	list := make([]Allocation, 0, len(rows)-1)
	for i, row := range rows[1:] {
		amount, err := strconv.ParseInt(row[1], 10, 64)
		if err != nil || amount <= 0 {
			return nil, fmt.Errorf("allocation %d: %q is not a positive whole number", i+1, row[1])
		}
		if strings.TrimSpace(row[2]) == "" {
			return nil, fmt.Errorf("allocation %d has no purpose", i+1)
		}
		list = append(list, Allocation{row[0], amount, row[2]})
	}
	return list, nil
}

// Build makes a genesis file from public inputs only. Everybody who runs it with the same inputs gets the same bytes, whatever the
// order of the inputs, so that nobody has to trust the person who publishes the file.
func (p Profile) Build(a *app.App, start time.Time, allocations []Allocation, gentxs []json.RawMessage) ([]byte, error) {
	if start.IsZero() || start.Nanosecond() != 0 {
		return nil, errors.New("the genesis time must be given in whole seconds")
	}
	cdc := a.AppCodec()
	base, err := json.Marshal(a.DefaultGenesis())
	if err != nil {
		return nil, err
	}
	doc := &genutiltypes.AppGenesis{AppName: "wanger", GenesisTime: start.UTC(), ChainID: p.ChainID, InitialHeight: 1, AppState: base}
	if err := p.Apply(cdc, doc); err != nil {
		return nil, err
	}
	var state app.GenesisState
	if err := json.Unmarshal(doc.AppState, &state); err != nil {
		return nil, err
	}

	allocations = slices.Clone(allocations)
	slices.SortFunc(allocations, func(x, y Allocation) int { return cmp.Compare(x.Address, y.Address) })
	free := map[string]int64{}
	accounts, balances, supply := authtypes.GenesisAccounts{}, []banktypes.Balance{}, sdk.NewCoins()
	for _, x := range allocations {
		address, err := sdk.AccAddressFromBech32(x.Address)
		if err != nil {
			return nil, fmt.Errorf("allocation to %q: %w", x.Address, err)
		}
		if _, twice := free[x.Address]; twice {
			return nil, fmt.Errorf("two allocations to %s", x.Address)
		}
		free[x.Address] = x.Amount
		accounts = append(accounts, authtypes.NewBaseAccount(address, nil, 0, 0))
		balances = append(balances, banktypes.Balance{Address: x.Address, Coins: coins(x.Amount)})
		supply = supply.Add(coins(x.Amount)...)
	}
	packed, err := authtypes.PackAccounts(accounts)
	if err != nil {
		return nil, err
	}
	sorted, err := p.checkGenTxs(a, gentxs, free)
	if err != nil {
		return nil, err
	}
	for _, err := range []error{
		change(cdc, state, authtypes.ModuleName, func(g *authtypes.GenesisState) { g.Accounts = packed }),
		change(cdc, state, banktypes.ModuleName, func(g *banktypes.GenesisState) { g.Balances, g.Supply = balances, supply }),
		change(cdc, state, genutiltypes.ModuleName, func(g *genutiltypes.GenesisState) { g.GenTxs = sorted }),
	} {
		if err != nil {
			return nil, err
		}
	}
	if doc.AppState, err = json.Marshal(state); err != nil {
		return nil, err
	}
	if _, err := p.Check(cdc, a.TxConfig(), a.BasicModuleManager, doc); err != nil {
		return nil, err
	}
	if _, err := Trial(doc); err != nil {
		return nil, err
	}
	return Canonical(doc)
}

// checkGenTxs finds mistakes that would otherwise show up when the network starts, and sorts the transactions by validator.
func (p Profile) checkGenTxs(a *app.App, gentxs []json.RawMessage, free map[string]int64) ([]json.RawMessage, error) {
	type entry struct {
		validator string
		tx        json.RawMessage
	}
	list, keys := []entry{}, map[string]string{}
	for i, raw := range gentxs {
		tx, err := genutiltypes.ValidateAndGetGenTx(raw, a.TxConfig().TxJSONDecoder(), genutiltypes.DefaultMessageValidator)
		if err != nil {
			return nil, fmt.Errorf("genesis transaction %d: %w", i+1, err)
		}
		msg, ok := tx.GetMsgs()[0].(*stakingtypes.MsgCreateValidator)
		if !ok {
			return nil, fmt.Errorf("genesis transaction %d does not create a validator", i+1)
		}
		operator, err := sdk.ValAddressFromBech32(msg.ValidatorAddress)
		if err != nil {
			return nil, err
		}
		owner := sdk.AccAddress(operator).String()
		name := fmt.Sprintf("validator %q (%s)", msg.Description.Moniker, owner)
		if msg.Value.Denom != app.BaseDenom || !msg.Value.Amount.IsInt64() || msg.Value.Amount.Int64() > free[owner] {
			return nil, fmt.Errorf("%s stakes %s but has %d%s", name, msg.Value, free[owner], app.BaseDenom)
		}
		key := hex.EncodeToString(msg.Pubkey.Value)
		if other := keys[key]; other != "" {
			return nil, fmt.Errorf("%s and %s have the same consensus key: that would be double signing", other, name)
		}
		keys[key] = name
		var compact bytes.Buffer
		if err := json.Compact(&compact, raw); err != nil {
			return nil, err
		}
		if slices.ContainsFunc(list, func(e entry) bool { return e.validator == msg.ValidatorAddress }) {
			return nil, fmt.Errorf("two genesis transactions for %s", name)
		}
		list = append(list, entry{msg.ValidatorAddress, compact.Bytes()})
	}
	slices.SortFunc(list, func(x, y entry) int { return cmp.Compare(x.validator, y.validator) })
	sorted := make([]json.RawMessage, len(list))
	for i, e := range list {
		sorted[i] = e.tx
	}
	return sorted, nil
}

type noOptions struct{}

func (noOptions) Get(string) any { return nil }

// Trial starts the chain in memory, which checks every signature and every rule of the genesis, and returns the hash of the state.
func Trial(doc *genutiltypes.AppGenesis) (hash []byte, err error) {
	defer func() { // modules panic when they do not like a genesis
		if r := recover(); r != nil {
			err = fmt.Errorf("the chain does not start with this genesis: %v", r)
		}
	}()
	a := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, noOptions{}, baseapp.SetChainID(doc.ChainID))
	params := doc.Consensus.Params.ToProto()
	if _, err := a.InitChain(&abci.RequestInitChain{Time: doc.GenesisTime, ChainId: doc.ChainID, ConsensusParams: &params, AppStateBytes: doc.AppState, InitialHeight: doc.InitialHeight}); err != nil {
		return nil, fmt.Errorf("the chain does not start with this genesis: %w", err)
	}
	res, err := a.FinalizeBlock(&abci.RequestFinalizeBlock{Height: doc.InitialHeight, Time: doc.GenesisTime})
	if err != nil {
		return nil, fmt.Errorf("the first block fails: %w", err)
	}
	return res.AppHash, nil
}

// Canonical writes a genesis file with sorted keys and without anything that depends on who wrote it.
func Canonical(doc *genutiltypes.AppGenesis) ([]byte, error) {
	raw, err := json.Marshal(doc)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var any any
	if err := decoder.Decode(&any); err != nil {
		return nil, err
	}
	out, err := json.MarshalIndent(any, "", " ")
	return append(out, '\n'), err
}

// Manifest is published and signed together with a genesis file.
type Manifest struct {
	ChainID       string    `json:"chain_id"`
	Network       string    `json:"network"`
	GenesisSHA256 string    `json:"genesis_sha256"`
	GenesisTime   time.Time `json:"genesis_time"`
	// TrialHash is the state after a trial in memory: the genesis and one empty block without a proposer. Another value on another computer
	// means that the software there works differently. It never appears on the chain, because a real first block also stores its proposer.
	TrialHash  string `json:"trial_hash"`
	Accounts   int    `json:"accounts"`
	Supply     string `json:"supply"`
	Validators int    `json:"genesis_validators"`
	Software   string `json:"software"`
	Commit     string `json:"commit"`
	Notice     string `json:"notice"`
}

const notice = "Test network. Its tokens have no value and it can be reset at any time."

// Describe checks the bytes of a genesis file and returns their manifest.
func (p Profile) Describe(a *app.App, file []byte, software, commit string) (Manifest, error) {
	doc, err := genutiltypes.AppGenesisFromReader(bytes.NewReader(file))
	if err != nil {
		return Manifest{}, err
	}
	report, err := p.Check(a.AppCodec(), a.TxConfig(), a.BasicModuleManager, doc)
	if err != nil {
		return Manifest{}, err
	}
	hash, err := Trial(doc)
	if err != nil {
		return Manifest{}, err
	}
	sum := sha256.Sum256(file)
	return Manifest{
		ChainID: doc.ChainID, Network: p.Name, GenesisSHA256: hex.EncodeToString(sum[:]), GenesisTime: doc.GenesisTime.UTC(), TrialHash: strings.ToUpper(hex.EncodeToString(hash)),
		Accounts: report.Accounts, Supply: report.Supply.String(), Validators: report.Validators, Software: software, Commit: commit, Notice: notice,
	}, nil
}
