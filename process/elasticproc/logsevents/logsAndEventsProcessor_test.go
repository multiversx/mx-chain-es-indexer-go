package logsevents

import (
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/multiversx/mx-chain-es-indexer-go/mock"
	elasticIndexer "github.com/multiversx/mx-chain-es-indexer-go/process/dataindexer"
	"github.com/multiversx/mx-chain-es-indexer-go/process/elasticproc/converters"
	"github.com/stretchr/testify/require"
)

func createMockArgs() ArgsLogsAndEventsProcessor {
	balanceConverter, _ := converters.NewBalanceConverter(10)
	return ArgsLogsAndEventsProcessor{
		PubKeyConverter:  &mock.PubkeyConverterMock{},
		Marshalizer:      &mock.MarshalizerMock{},
		BalanceConverter: balanceConverter,
		Hasher:           &mock.HasherMock{},
	}
}

func TestNewLogsAndEventsProcessor(t *testing.T) {
	t.Parallel()

	args := createMockArgs()
	args.PubKeyConverter = nil
	_, err := NewLogsAndEventsProcessor(args)
	require.Equal(t, elasticIndexer.ErrNilPubkeyConverter, err)

	args = createMockArgs()
	args.Marshalizer = nil
	_, err = NewLogsAndEventsProcessor(args)
	require.Equal(t, elasticIndexer.ErrNilMarshalizer, err)

	args = createMockArgs()
	args.BalanceConverter = nil
	_, err = NewLogsAndEventsProcessor(args)
	require.Equal(t, elasticIndexer.ErrNilBalanceConverter, err)

	args = createMockArgs()
	args.Hasher = nil
	_, err = NewLogsAndEventsProcessor(args)
	require.Equal(t, elasticIndexer.ErrNilHasher, err)

	args = createMockArgs()
	proc, err := NewLogsAndEventsProcessor(args)
	require.NotNil(t, proc)
	require.Nil(t, err)
}

func TestLogsAndEventsProcessor_ExtractDataFromLogsAndPutInAltered(t *testing.T) {
	t.Parallel()

	logsAndEvents := []*transaction.LogData{
		nil,
		{
			TxHash: hex.EncodeToString([]byte("h3")),
			Log: &transaction.Log{
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(core.SCDeployIdentifier),
						Topics:     [][]byte{[]byte("addr1"), []byte("addr2"), []byte("codeHash")},
					},
				},
			},
		},
		{
			TxHash: hex.EncodeToString([]byte("h1")),
			Log: &transaction.Log{
				Address: []byte("address"),
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(core.BuiltInFunctionESDTNFTTransfer),
						Topics:     [][]byte{[]byte("my-token"), big.NewInt(0).SetUint64(1).Bytes(), big.NewInt(100).Bytes(), []byte("receiver")},
					},
				},
			},
		},
		{
			TxHash: hex.EncodeToString([]byte("h2")),
			Log: &transaction.Log{
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(core.BuiltInFunctionESDTTransfer),
						Topics:     [][]byte{[]byte("esdt"), big.NewInt(0).Bytes(), big.NewInt(0).SetUint64(100).Bytes(), []byte("receiver")},
					},
					nil,
				},
			},
		},
		{
			TxHash: hex.EncodeToString([]byte("h4")),
			Log: &transaction.Log{
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(issueSemiFungibleESDTFunc),
						Topics:     [][]byte{[]byte("SEMI-abcd"), []byte("semi-token"), []byte("SEMI"), []byte(core.SemiFungibleESDT)},
					},
					nil,
				},
			},
		},
		{
			TxHash: hex.EncodeToString([]byte("h5")),
			Log: &transaction.Log{
				Address: []byte("contract"),
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(delegateFunc),
						Topics:     [][]byte{big.NewInt(1000).Bytes(), big.NewInt(1000000000).Bytes(), big.NewInt(10).Bytes(), big.NewInt(1000000000).Bytes()},
					},
				},
			},
		},
		{
			TxHash: hex.EncodeToString([]byte("h6")),
			Log: &transaction.Log{
				Address: []byte("contract-second"),
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(delegateFunc),
						Topics:     [][]byte{big.NewInt(1000).Bytes(), big.NewInt(1000000000).Bytes(), big.NewInt(10).Bytes(), big.NewInt(1000000000).Bytes()},
					},
				},
			},
		},
	}

	res := &data.PreparedResults{
		Transactions: []*data.Transaction{
			{
				Hash: "6831",
			},
		},
		ScResults: []*data.ScResult{
			{
				Hash: "6832",
			},
		},
	}

	args := createMockArgs()
	balanceConverter, _ := converters.NewBalanceConverter(10)
	args.BalanceConverter = balanceConverter
	proc, _ := NewLogsAndEventsProcessor(args)

	resLogs := proc.ExtractDataFromLogs(logsAndEvents, res, core.MetachainShardId, 3, 1000000)
	require.NotNil(t, resLogs.Tokens)
	require.True(t, res.Transactions[0].HasOperations)
	require.True(t, res.ScResults[0].HasOperations)
	require.True(t, res.Transactions[0].HasLogs)
	require.True(t, res.ScResults[0].HasLogs)

	require.Equal(t, &data.ScDeployInfo{
		TxHash:       "6833",
		Creator:      "6164647232",
		CurrentOwner: "6164647232",
		Timestamp:    uint64(1000),
		TimestampMs:  uint64(1000000),
		CodeHash:     []byte("codeHash"),
	}, resLogs.ScDeploys["6164647231"])

	require.Equal(t, &data.TokenInfo{
		Name:         "semi-token",
		Ticker:       "SEMI",
		Token:        "SEMI-abcd",
		Type:         core.SemiFungibleESDT,
		Timestamp:    1000,
		TimestampMs:  1000000,
		Issuer:       "61646472",
		CurrentOwner: "61646472",
		OwnersHistory: []*data.OwnerData{
			{
				Address:     "61646472",
				Timestamp:   1000,
				TimestampMs: 1000000,
			},
		},
		Properties: &data.TokenProperties{},
	}, resLogs.TokensInfo[0])

	require.Equal(t, &data.Delegator{
		Address:        "61646472",
		Contract:       "636f6e7472616374",
		ActiveStakeNum: 0.1,
		ActiveStake:    "1000000000",
		Timestamp:      1000,
		TimestampMs:    1000000,
	}, resLogs.Delegators["61646472636f6e7472616374"])
	require.Equal(t, &data.Delegator{
		Address:        "61646472",
		Contract:       "636f6e74726163742d7365636f6e64",
		ActiveStakeNum: 0.1,
		ActiveStake:    "1000000000",
		Timestamp:      1000,
		TimestampMs:    1000000,
	}, resLogs.Delegators["61646472636f6e74726163742d7365636f6e64"])
}

func TestLogsAndEventsProcessor_PrepareLogsForDB(t *testing.T) {
	t.Parallel()

	logsAndEvents := []*transaction.LogData{
		nil,
		{
			TxHash: hex.EncodeToString([]byte("txHash")),
			Log: &transaction.Log{
				Address: []byte("address"),
				Events: []*transaction.Event{
					{
						Address:        []byte("addr"),
						Identifier:     []byte(core.BuiltInFunctionESDTNFTTransfer),
						Topics:         [][]byte{[]byte("my-token"), big.NewInt(0).SetUint64(1).Bytes(), []byte("receiver")},
						AdditionalData: [][]byte{[]byte("something")},
					},
				},
			},
		},
	}

	args := createMockArgs()
	proc, _ := NewLogsAndEventsProcessor(args)

	result := proc.ExtractDataFromLogs(logsAndEvents, &data.PreparedResults{ScResults: []*data.ScResult{
		{
			Hash:           "747848617368",
			OriginalTxHash: "orignalHash",
		},
	}}, 0, 3, 1234000)

	result.DBLogs[0].UUID = ""

	require.Equal(t, &data.Logs{
		ID:             "747848617368",
		Address:        "61646472657373",
		OriginalTxHash: "orignalHash",
		Timestamp:      1234,
		TimestampMs:    1234000,
		Events: []*data.Event{
			{
				Address:        "61646472",
				Identifier:     core.BuiltInFunctionESDTNFTTransfer,
				Topics:         [][]byte{[]byte("my-token"), big.NewInt(0).SetUint64(1).Bytes(), []byte("receiver")},
				AdditionalData: [][]byte{[]byte("something")},
			},
		},
	}, result.DBLogs[0])
}

func TestLogsAndEventsProcessor_ExtractDataFromLogsNFTBurn(t *testing.T) {
	t.Parallel()

	logsAndEventsSlice := make([]*transaction.LogData, 1)
	logsAndEventsSlice[0] = &transaction.LogData{
		TxHash: "h1",
		Log: &transaction.Log{
			Address: []byte("address"),
			Events: []*transaction.Event{
				{
					Address:    []byte("addr"),
					Identifier: []byte(core.BuiltInFunctionESDTNFTBurn),
					Topics:     [][]byte{[]byte("MY-NFT"), big.NewInt(2).Bytes(), big.NewInt(1).Bytes()},
				},
			},
		},
	}

	res := &data.PreparedResults{
		Transactions: []*data.Transaction{
			{
				Hash: "6831",
			},
		},
		ScResults: []*data.ScResult{
			{
				Hash: "6832",
			},
		},
	}

	args := createMockArgs()
	balanceConverter, _ := converters.NewBalanceConverter(10)
	args.BalanceConverter = balanceConverter
	proc, _ := NewLogsAndEventsProcessor(args)

	resLogs := proc.ExtractDataFromLogs(logsAndEventsSlice, res, 2, 3, 1000000)
	require.Equal(t, 1, resLogs.TokensSupply.Len())

	tokensSupply := resLogs.TokensSupply.GetAll()
	require.Equal(t, "MY-NFT", tokensSupply[0].Token)
	require.Equal(t, "MY-NFT-02", tokensSupply[0].Identifier)
	require.Equal(t, uint64(1000), tokensSupply[0].Timestamp)
	require.Equal(t, uint64(1000000), tokensSupply[0].TimestampMs)
}

func TestPrepareLogsAndEvents_LogEvents(t *testing.T) {
	t.Parallel()

	logsAndEvents := []*transaction.LogData{
		{
			TxHash: hex.EncodeToString([]byte("txHash")),
			Log: &transaction.Log{
				Address: []byte("address"),
				Events: []*transaction.Event{
					{
						Address:        []byte("addr"),
						Identifier:     []byte(core.BuiltInFunctionESDTNFTTransfer),
						Topics:         [][]byte{[]byte("my-token"), big.NewInt(0).SetUint64(1).Bytes(), []byte("receiver")},
						AdditionalData: [][]byte{[]byte("something")},
					},
					{
						Address:        []byte("addr"),
						Identifier:     []byte(core.SCDeployIdentifier),
						Topics:         [][]byte{[]byte("my-token"), big.NewInt(0).SetUint64(1).Bytes()},
						Data:           []byte("here"),
						AdditionalData: [][]byte{[]byte("something")},
					},
				},
			},
		},
	}

	args := createMockArgs()
	proc, _ := NewLogsAndEventsProcessor(args)

	results := proc.ExtractDataFromLogs(logsAndEvents, &data.PreparedResults{ScResults: []*data.ScResult{
		{
			Hash:           "747848617368",
			OriginalTxHash: "originalHash",
		},
	}}, 1, 3, 1234000)

	results.DBEvents[0].UUID = ""
	results.DBEvents[1].UUID = ""

	require.Equal(t, []*data.LogEvent{
		{
			ID:             "747848617368-1-0",
			TxHash:         "747848617368",
			OriginalTxHash: "originalHash",
			LogAddress:     "61646472657373",
			Address:        "61646472",
			Identifier:     "ESDTNFTTransfer",
			AdditionalData: []string{"736f6d657468696e67"},
			Topics:         []string{"6d792d746f6b656e", "01", "7265636569766572"},
			Order:          0,
			ShardID:        1,
			Timestamp:      1234,
			TimestampMs:    1234000,
			TxOrder:        0,
		},
		{
			ID:             "747848617368-1-1",
			TxHash:         "747848617368",
			OriginalTxHash: "originalHash",
			LogAddress:     "61646472657373",
			Address:        "61646472",
			Identifier:     "SCDeploy",
			Data:           "68657265",
			AdditionalData: []string{"736f6d657468696e67"},
			Topics:         []string{"6d792d746f6b656e", "01"},
			Order:          1,
			ShardID:        1,
			Timestamp:      1234,
			TimestampMs:    1234000,
			TxOrder:        0,
		},
	}, results.DBEvents)
}

func TestHexEncodeSlice(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string(nil), hexEncodeSlice(nil))
	require.Equal(t, []string(nil), hexEncodeSlice([][]byte{}))
	require.Equal(t, []string{"61", ""}, hexEncodeSlice([][]byte{[]byte("a"), nil}))
	require.Equal(t, []string{""}, hexEncodeSlice([][]byte{big.NewInt(0).Bytes()}))
	require.Equal(t, []string{"61", "62"}, hexEncodeSlice([][]byte{[]byte("a"), []byte("b")}))
}

func TestLogsAndEventsProcessor_ExtractDataFromLogsMoreDelegatorEventsInTheSameBlock(t *testing.T) {
	t.Parallel()

	delegatorEvent := func(txHash string, identifier string, topics ...[]byte) *transaction.LogData {
		return &transaction.LogData{
			TxHash: hex.EncodeToString([]byte(txHash)),
			Log: &transaction.Log{
				Address: []byte("contract"),
				Events: []*transaction.Event{
					{
						Address:    []byte("addr"),
						Identifier: []byte(identifier),
						Topics:     topics,
					},
				},
			},
		}
	}
	value := func(v int64) []byte {
		return big.NewInt(v).Bytes()
	}

	// the delegation contract merges the undelegations of an epoch in the same fund, so both undelegations
	// have the same fund key and, in this case, the same value
	logsAndEvents := []*transaction.LogData{
		delegatorEvent("h1", delegateFunc, value(1000), value(1000), value(1), value(1000)),
		delegatorEvent("h2", unDelegateFunc, value(100), value(900), value(1), value(900), []byte("f1")),
		delegatorEvent("h3", unDelegateFunc, value(100), value(800), value(1), value(800), []byte("f1")),
		delegatorEvent("h4", withdrawFunc, value(50), value(800), value(1), value(800), []byte("false"), []byte("f0")),
	}

	proc, _ := NewLogsAndEventsProcessor(createMockArgs())
	resLogs := proc.ExtractDataFromLogs(logsAndEvents, &data.PreparedResults{}, core.MetachainShardId, 3, 1000000)

	require.Len(t, resLogs.Delegators, 1)
	delegator := resLogs.Delegators["61646472636f6e7472616374"]
	require.NotNil(t, delegator)

	// the state of the delegator comes from the latest event, while all the undelegations and withdrawals are kept
	require.Equal(t, "800", delegator.ActiveStake)
	require.False(t, delegator.ShouldDelete)
	require.Equal(t, []string{hex.EncodeToString([]byte("f0"))}, delegator.WithdrawFundIDs)
	require.Len(t, delegator.UnDelegateInfo, 2)
	for _, unDelegate := range delegator.UnDelegateInfo {
		require.Equal(t, hex.EncodeToString([]byte("f1")), unDelegate.ID)
		require.Equal(t, "100", unDelegate.Value)
		require.Equal(t, uint64(1000000), unDelegate.TimestampMs)
	}
}
