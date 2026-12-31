// Package encoding gives programs outside the node the codecs of the chain.
package encoding

import (
	"sync"

	dbm "github.com/cosmos/cosmos-db"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/client"
	"github.com/cosmos/cosmos-sdk/codec"
	codectypes "github.com/cosmos/cosmos-sdk/codec/types"
	servertypes "github.com/cosmos/cosmos-sdk/server/types"

	"github.com/arazshirafkan/Wanger-blockchain/chain/app"
)

type Encoding struct {
	InterfaceRegistry codectypes.InterfaceRegistry
	Codec             codec.Codec
	TxConfig          client.TxConfig
}

type noOptions struct{}

func (noOptions) Get(string) any { return nil }

var _ servertypes.AppOptions = noOptions{}

// Default returns the codecs with every message of the chain.
var Default = sync.OnceValue(func() Encoding {
	a := app.New(log.NewNopLogger(), dbm.NewMemDB(), true, noOptions{})
	return Encoding{a.InterfaceRegistry(), a.AppCodec(), a.TxConfig()}
})
