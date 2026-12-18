package logsevents

import (
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/multiversx/mx-chain-es-indexer-go/mock"
	"github.com/stretchr/testify/require"
)

func TestLogsAndEventsProcessor_SerializeLogs(t *testing.T) {
	t.Parallel()

	logs := []*data.Logs{
		{
			ID:        "747848617368",
			Address:   "61646472657373",
			Timestamp: 1234,
			Events: []*data.Event{
				{
					Address:    "61646472",
					Identifier: core.BuiltInFunctionESDTNFTTransfer,
					Topics:     [][]byte{[]byte("my-token"), big.NewInt(0).SetUint64(1).Bytes(), []byte("receiver")},
					Data:       []byte("data"),
					Order:      0,
				},
			},
		},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := (&logsAndEventsProcessor{}).SerializeLogs(logs, buffSlice, "logs")
	require.Nil(t, err)

	expectedRes := `{ "update" : { "_index":"logs", "_id" : "747848617368" } }
{"scripted_upsert": true, "script": {"source": "if ('create' == ctx.op) {ctx._source = params.log} else {if (ctx._source.containsKey('timestamp')) {if (ctx._source.timestamp <= params.log.timestamp) {ctx._source = params.log}} else {ctx._source = params.log}}","lang": "painless","params": { "log": {"uuid":"","address":"61646472657373","events":[{"address":"61646472","identifier":"ESDTNFTTransfer","topics":["bXktdG9rZW4=","AQ==","cmVjZWl2ZXI="],"data":"ZGF0YQ==","order":0}],"timestamp":1234} }},"upsert": {}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestLogsAndEventsProcessor_SerializeSCDeploys(t *testing.T) {
	t.Parallel()

	scDeploys := map[string]*data.ScDeployInfo{
		"scAddr": {
			Creator:     "creator",
			Timestamp:   123,
			TxHash:      "hash",
			TimestampMs: 123000,
		},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := (&logsAndEventsProcessor{}).SerializeSCDeploys(scDeploys, buffSlice, "scdeploys")
	require.Nil(t, err)

	expectedRes := `{ "update" : { "_index":"scdeploys", "_id" : "scAddr" } }
{"script": {"source": "boolean hasTxHash = params.elem.upgradeTxHash != null && params.elem.upgradeTxHash != '';if (hasTxHash && ctx._source.deployTxHash == params.elem.upgradeTxHash) {return;}if (!ctx._source.containsKey('upgrades') || ctx._source.upgrades == null) {ctx._source.upgrades = [params.elem];} else {if (hasTxHash) {ctx._source.upgrades.removeIf(upgrade -> upgrade.upgradeTxHash == params.elem.upgradeTxHash);}ctx._source.upgrades.add(params.elem);}","lang": "painless","params": {"elem": {"upgradeTxHash":"hash","upgrader":"creator","timestamp":123,"timestampMs":123000,"codeHash":null}}},"upsert": {"deployTxHash":"hash","deployer":"creator","currentOwner":"","initialCodeHash":null,"timestamp":123,"timestampMs":123000,"upgrades":[],"owners":[]}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestLogsAndEventsProcessor_SerializeChangeOwnerOperations(t *testing.T) {
	t.Parallel()

	changeOwnerOperations := map[string]*data.OwnerData{
		"scAddr": {
			TxHash:      "hash",
			Address:     "newOwner",
			Timestamp:   123,
			TimestampMs: 123000,
		},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := (&logsAndEventsProcessor{}).SerializeChangeOwnerOperations(changeOwnerOperations, buffSlice, "scdeploys")
	require.Nil(t, err)

	// an owner change is identified by its transaction hash: the previous entry with the same hash is removed before the add
	expectedRes := `{ "update" : { "_index":"scdeploys", "_id" : "scAddr" } }
{"scripted_upsert": true, "script": {"source": "if ('create' == ctx.op) {return} else {ctx._source.currentOwner = params.ownerData.address;if (!ctx._source.containsKey('owners') || ctx._source.owners == null) {ctx._source.owners = [params.ownerData];} else {if (params.ownerData.txHash != null && params.ownerData.txHash != '') {ctx._source.owners.removeIf(owner -> owner.txHash == params.ownerData.txHash);}ctx._source.owners.add(params.ownerData);}}","lang": "painless","params": { "ownerData": {"txHash":"hash","address":"newOwner","timestamp":123,"timestampMs":123000} }},"upsert": {}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestSerializeTokens(t *testing.T) {
	t.Parallel()

	tok1 := &data.TokenInfo{
		Name:         "TokenName",
		Ticker:       "TKN",
		Token:        "TKN-01234",
		Timestamp:    50000,
		Issuer:       "erd123",
		Type:         core.SemiFungibleESDT,
		CurrentOwner: "erd123",
		OwnersHistory: []*data.OwnerData{
			{
				Address:   "erd123",
				Timestamp: 50000,
			},
		},
	}
	tok2 := &data.TokenInfo{
		Name:         "Token2",
		Ticker:       "TKN2",
		Token:        "TKN2-51234",
		Issuer:       "erd1231213123",
		Timestamp:    60000,
		Type:         core.NonFungibleESDT,
		CurrentOwner: "abde123456",
		OwnersHistory: []*data.OwnerData{
			{
				TxHash:    "6831",
				Address:   "abde123456",
				Timestamp: 60000,
			},
		},
		TransferOwnership: true,
	}
	tokens := []*data.TokenInfo{tok1, tok2}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := (&logsAndEventsProcessor{}).SerializeTokens(tokens, nil, buffSlice, "tokens")
	require.Nil(t, err)
	require.Equal(t, 1, len(buffSlice.Buffers()))

	expectedRes := `{ "update" : { "_index":"tokens", "_id" : "TKN-01234" } }
{"script": {"source": "if (ctx._source.containsKey('roles')) {HashMap roles = ctx._source.roles;ctx._source = params.token;ctx._source.roles = roles}","lang": "painless","params": {"token": {"name":"TokenName","ticker":"TKN","token":"TKN-01234","issuer":"erd123","currentOwner":"erd123","numDecimals":0,"type":"SemiFungibleESDT","timestamp":50000,"ownersHistory":[{"address":"erd123","timestamp":50000}]}}},"upsert": {"name":"TokenName","ticker":"TKN","token":"TKN-01234","issuer":"erd123","currentOwner":"erd123","numDecimals":0,"type":"SemiFungibleESDT","timestamp":50000,"ownersHistory":[{"address":"erd123","timestamp":50000}]}}
{ "update" : { "_index":"tokens", "_id" : "TKN2-51234" } }
{"script": {"source": "if (!ctx._source.containsKey('ownersHistory') || ctx._source.ownersHistory == null) {ctx._source.ownersHistory = [params.elem];} else {List history = ctx._source.ownersHistory;for (int i = history.size() - 1; i >= 0; i--) {def owner = history.get(i);if (owner.address != params.elem.address) {continue;}boolean sameTx = params.elem.txHash != null && owner.txHash == params.elem.txHash;boolean isIssuance = i == 0 && owner.address == ctx._source.issuer && owner.timestamp == ctx._source.timestamp && owner.timestampMs == ctx._source.timestampMs;boolean legacySameBlock = !isIssuance && owner.txHash == null && owner.timestamp == params.elem.timestamp && owner.timestampMs == params.elem.timestampMs;if (sameTx || legacySameBlock) {history.remove(i);}}history.add(params.elem);}ctx._source.currentOwner = params.owner;","lang": "painless","params": {"elem": {"txHash":"6831","address":"abde123456","timestamp":60000}, "owner": "abde123456"}},"upsert": {"name":"Token2","ticker":"TKN2","token":"TKN2-51234","issuer":"erd1231213123","currentOwner":"abde123456","numDecimals":0,"type":"NonFungibleESDT","timestamp":60000,"ownersHistory":[{"txHash":"6831","address":"abde123456","timestamp":60000}]}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestLogsAndEventsProcessor_SerializeDelegators(t *testing.T) {
	t.Parallel()

	delegator1 := &data.Delegator{
		Address:        "addr1",
		Contract:       "contract1",
		ActiveStake:    "100000000000000",
		ActiveStakeNum: 0.1,
	}

	delegators := map[string]*data.Delegator{
		"key1": delegator1,
	}

	logsProc := &logsAndEventsProcessor{
		hasher: &mock.HasherMock{},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := logsProc.SerializeDelegators(delegators, buffSlice, "delegators")
	require.Nil(t, err)

	expectedRes := `{ "update" : { "_index":"delegators", "_id" : "/GeogJjDjtpxnceK9t6+BVBYWuuJHbjmsWK0/1BlH9c=" } }
{"scripted_upsert": true, "script": {"source": "if ('create' == ctx.op) {ctx._source = params.delegator} else {ctx._source.activeStake = params.delegator.activeStake;ctx._source.activeStakeNum = params.delegator.activeStakeNum;ctx._source.timestamp = params.delegator.timestamp;ctx._source.timestampMs = params.delegator.timestampMs;}","lang": "painless","params": { "delegator": {"address":"addr1","contract":"contract1","timestamp":0,"activeStake":"100000000000000","activeStakeNum":0.1} }},"upsert": {}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestLogsAndEventsProcessor_SerializeDelegatorsUnDelegate(t *testing.T) {
	t.Parallel()

	// two undelegations in the same block with the same fund key and value: both of them should be kept
	unDelegate := &data.UnDelegate{
		Timestamp:   123,
		TimestampMs: 123000,
		ID:          "01",
		Value:       "50000000000000",
		ValueNum:    0.05,
	}
	delegator1 := &data.Delegator{
		Address:        "addr1",
		Contract:       "contract1",
		ActiveStake:    "100000000000000",
		ActiveStakeNum: 0.1,
		Timestamp:      123,
		TimestampMs:    123000,
		UnDelegateInfo: []*data.UnDelegate{unDelegate, unDelegate},
	}

	delegators := map[string]*data.Delegator{
		"key1": delegator1,
	}

	logsProc := &logsAndEventsProcessor{
		hasher: &mock.HasherMock{},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := logsProc.SerializeDelegators(delegators, buffSlice, "delegators")
	require.Nil(t, err)

	// the undelegations of the block replace the ones with the same block timestamp, so indexing the block again gives the same result
	expectedRes := `{ "update" : { "_index":"delegators", "_id" : "/GeogJjDjtpxnceK9t6+BVBYWuuJHbjmsWK0/1BlH9c=" } }
{"scripted_upsert": true, "script": {"source": "if ('create' == ctx.op) {ctx._source = params.delegator;} else {ctx._source.activeStake = params.delegator.activeStake;ctx._source.activeStakeNum = params.delegator.activeStakeNum;ctx._source.timestamp = params.delegator.timestamp;ctx._source.timestampMs = params.delegator.timestampMs;}if (params.unDelegates.size() > 0) {if (!ctx._source.containsKey('unDelegateInfo') || ctx._source.unDelegateInfo == null) {ctx._source.unDelegateInfo = new ArrayList();}ctx._source.unDelegateInfo.removeIf(info -> info.timestampMs == params.timestampMs);ctx._source.unDelegateInfo.addAll(params.unDelegates);}if (params.withdrawIds.size() > 0 && ctx._source.containsKey('unDelegateInfo') && ctx._source.unDelegateInfo != null) {ctx._source.unDelegateInfo.removeIf(info -> params.withdrawIds.contains(info.id));if (ctx._source.unDelegateInfo.size() == 0) {ctx._source.remove('unDelegateInfo');}}","lang": "painless","params": { "delegator": {"address":"addr1","contract":"contract1","timestamp":123,"timestampMs":123000,"activeStake":"100000000000000","activeStakeNum":0.1}, "timestampMs": 123000, "unDelegates": [{"timestamp":123,"timestampMs":123000,"id":"01","value":"50000000000000","valueNum":0.05},{"timestamp":123,"timestampMs":123000,"id":"01","value":"50000000000000","valueNum":0.05}], "withdrawIds": [] }},"upsert": {}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestLogsAndEventsProcessor_SerializeDelegatorsWithdraw(t *testing.T) {
	t.Parallel()

	delegator1 := &data.Delegator{
		Address:         "addr1",
		Contract:        "contract1",
		ActiveStake:     "100000000000000",
		ActiveStakeNum:  0.1,
		Timestamp:       123,
		TimestampMs:     123000,
		WithdrawFundIDs: []string{"01", "02"},
	}

	delegators := map[string]*data.Delegator{
		"key1": delegator1,
	}

	logsProc := &logsAndEventsProcessor{
		hasher: &mock.HasherMock{},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := logsProc.SerializeDelegators(delegators, buffSlice, "delegators")
	require.Nil(t, err)

	expectedRes := `{ "update" : { "_index":"delegators", "_id" : "/GeogJjDjtpxnceK9t6+BVBYWuuJHbjmsWK0/1BlH9c=" } }
{"scripted_upsert": true, "script": {"source": "if ('create' == ctx.op) {ctx._source = params.delegator;} else {ctx._source.activeStake = params.delegator.activeStake;ctx._source.activeStakeNum = params.delegator.activeStakeNum;ctx._source.timestamp = params.delegator.timestamp;ctx._source.timestampMs = params.delegator.timestampMs;}if (params.unDelegates.size() > 0) {if (!ctx._source.containsKey('unDelegateInfo') || ctx._source.unDelegateInfo == null) {ctx._source.unDelegateInfo = new ArrayList();}ctx._source.unDelegateInfo.removeIf(info -> info.timestampMs == params.timestampMs);ctx._source.unDelegateInfo.addAll(params.unDelegates);}if (params.withdrawIds.size() > 0 && ctx._source.containsKey('unDelegateInfo') && ctx._source.unDelegateInfo != null) {ctx._source.unDelegateInfo.removeIf(info -> params.withdrawIds.contains(info.id));if (ctx._source.unDelegateInfo.size() == 0) {ctx._source.remove('unDelegateInfo');}}","lang": "painless","params": { "delegator": {"address":"addr1","contract":"contract1","timestamp":123,"timestampMs":123000,"activeStake":"100000000000000","activeStakeNum":0.1}, "timestampMs": 123000, "unDelegates": [], "withdrawIds": ["01","02"] }},"upsert": {}}
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}

func TestLogsAndEventsProcessor_SerializeDelegatorsDelete(t *testing.T) {
	t.Parallel()

	delegator1 := &data.Delegator{
		Address:      "addr1",
		Contract:     "contract1",
		ShouldDelete: true,
	}

	delegators := map[string]*data.Delegator{
		"key1": delegator1,
	}

	logsProc := &logsAndEventsProcessor{
		hasher: &mock.HasherMock{},
	}

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)
	err := logsProc.SerializeDelegators(delegators, buffSlice, "delegators")
	require.Nil(t, err)

	expectedRes := `{ "delete" : { "_index": "delegators", "_id" : "/GeogJjDjtpxnceK9t6+BVBYWuuJHbjmsWK0/1BlH9c=" } }
`
	require.Equal(t, expectedRes, buffSlice.Buffers()[0].String())
}
