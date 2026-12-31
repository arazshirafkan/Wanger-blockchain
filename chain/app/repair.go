package app

import (
	"fmt"
	"slices"

	dbm "github.com/cosmos/cosmos-db"
	"github.com/cosmos/iavl"

	"cosmossdk.io/log/v2"

	"github.com/cosmos/cosmos-sdk/store/v2/rootmulti"
	storetypes "github.com/cosmos/cosmos-sdk/store/v2/types"
	"github.com/cosmos/cosmos-sdk/store/v2/wrapper"
)

// repairInterruptedCommit removes what a node wrote of a block before it died inside the commit.
//
// A block counts from the moment its commit info is written, which is the last step. The stores are written before that,
// one after the other, and a large one in several parts. iavl v1.2.9 takes a version for complete as soon as one node of it
// is on the disk, and then refuses to write it again: the node could never start again. Nothing that is removed here was
// ever part of the state, and CometBFT hands in the block once more. See U5 in docs/security/UPSTREAM_REPORTS.md.
func repairInterruptedCommit(db dbm.DB, logger log.Logger, keys map[string]*storetypes.KVStoreKey, disableFastNode bool) error {
	height := rootmulti.GetLatestVersion(db)
	committed := map[string]bool{}
	if height > 0 {
		info, err := rootmulti.NewStore(db, log.NewNopLogger()).GetCommitInfo(height)
		if err != nil {
			return fmt.Errorf("commit info of height %d: %w", height, err)
		}
		for _, store := range info.StoreInfos {
			committed[store.Name] = true
		}
	}
	names := make([]string, 0, len(keys))
	for name := range keys {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		data := dbm.NewPrefixDB(db, []byte("s/k:"+name+"/"))
		var removed bool
		var err error
		if committed[name] {
			removed, err = dropLaterVersions(data, height, disableFastNode)
		} else {
			// New with an upgrade or on a new chain: it has no committed version at all.
			removed, err = dropAll(data)
		}
		if err != nil {
			return fmt.Errorf("store %s: %w", name, err)
		}
		if removed {
			logger.Warn("removed an unfinished block from a store", "store", name, "committed_height", height)
		}
	}
	return nil
}

func dropLaterVersions(data dbm.DB, height int64, disableFastNode bool) (bool, error) {
	const cache = 10_000
	if !iavl.NewMutableTree(wrapper.NewDBWrapper(data), 0, true, log.NewNopLogger()).VersionExists(height + 1) {
		return false, nil
	}
	tree := iavl.NewMutableTree(wrapper.NewDBWrapper(data), cache, disableFastNode, log.NewNopLogger())
	return true, tree.LoadVersionForOverwriting(height)
}

func dropAll(data dbm.DB) (bool, error) {
	removed := false
	for {
		var found [][]byte
		it, err := data.Iterator(nil, nil)
		if err != nil {
			return removed, err
		}
		for ; it.Valid() && len(found) < 10_000; it.Next() {
			found = append(found, slices.Clone(it.Key()))
		}
		if err := it.Error(); err != nil {
			_ = it.Close()
			return removed, err
		}
		if err := it.Close(); err != nil {
			return removed, err
		}
		if len(found) == 0 {
			return removed, nil
		}
		for _, key := range found {
			if err := data.Delete(key); err != nil {
				return removed, err
			}
		}
		removed = true
	}
}
