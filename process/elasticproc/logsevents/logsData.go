package logsevents

import (
	"github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/multiversx/mx-chain-es-indexer-go/process/elasticproc/converters"
	"github.com/multiversx/mx-chain-es-indexer-go/process/elasticproc/tokeninfo"
)

type logsData struct {
	timestamp               uint64
	timestampMs             uint64
	txHashStatusInfoProc    txHashStatusInfoHandler
	tokens                  data.TokensHandler
	tokensSupply            data.TokensHandler
	txsMap                  map[string]*data.Transaction
	scrsMap                 map[string]*data.ScResult
	scDeploys               map[string]*data.ScDeployInfo
	changeOwnerOperations   map[string]*data.OwnerData
	delegators              map[string]*data.Delegator
	tokensInfo              []*data.TokenInfo
	nftsDataUpdates         []*data.NFTDataUpdate
	tokenRolesAndProperties *tokeninfo.TokenRolesAndProperties
}

func newLogsData(
	txs []*data.Transaction,
	scrs []*data.ScResult,
	timestampMs uint64,
) *logsData {
	ld := &logsData{}

	ld.txsMap = converters.ConvertTxsSliceIntoMap(txs)
	ld.scrsMap = converters.ConvertScrsSliceIntoMap(scrs)
	ld.tokens = data.NewTokensInfo()
	ld.tokensSupply = data.NewTokensInfo()
	ld.timestamp = converters.MillisecondsToSeconds(timestampMs)
	ld.scDeploys = make(map[string]*data.ScDeployInfo)
	ld.tokensInfo = make([]*data.TokenInfo, 0)
	ld.delegators = make(map[string]*data.Delegator)
	ld.changeOwnerOperations = make(map[string]*data.OwnerData)
	ld.nftsDataUpdates = make([]*data.NFTDataUpdate, 0)
	ld.tokenRolesAndProperties = tokeninfo.NewTokenRolesAndProperties()
	ld.txHashStatusInfoProc = newTxHashStatusInfoProcessor()
	ld.timestampMs = timestampMs

	return ld
}

// addDelegator adds the delegator from an event of the block. A delegator can have more events in the same block
// (the delegation contract merges all the undelegations of an epoch in the same fund, so they have the same fund key):
// the events are processed in order, so the state of the delegator is taken from the latest event, while the
// undelegations and the withdrawals of all the events are kept
func (ld *logsData) addDelegator(delegator *data.Delegator) {
	key := delegator.Address + delegator.Contract
	previous, found := ld.delegators[key]
	if found {
		delegator.UnDelegateInfo = append(previous.UnDelegateInfo, delegator.UnDelegateInfo...)
		delegator.WithdrawFundIDs = append(previous.WithdrawFundIDs, delegator.WithdrawFundIDs...)
	}

	ld.delegators[key] = delegator
}
