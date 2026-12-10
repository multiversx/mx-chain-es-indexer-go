//go:build integrationtests

package integrationtests

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	dataBlock "github.com/multiversx/mx-chain-core-go/data/block"
	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	indexerdata "github.com/multiversx/mx-chain-es-indexer-go/process/dataindexer"
	"github.com/stretchr/testify/require"
)

func TestIssueTokenAndTransferOwnership(t *testing.T) {
	setLogLevelDebug()

	esClient, err := createESClient(esURL)
	require.Nil(t, err)

	esProc, err := CreateElasticProcessor(esClient)
	require.Nil(t, err)

	body := &dataBlock.Body{}
	header := &dataBlock.Header{
		Round:     50,
		TimeStamp: 5040,
		ShardID:   core.MetachainShardId,
	}

	address1 := "erd1v7e552pz9py4hv6raan0c4jflez3e6csdmzcgrncg0qrnk4tywvsqx0h5j"
	address2 := "erd1acjlnuhkd8773sqhmw85r0ur4lcyuqgm0n69h9ttxh0gwxtuuzxq4lckh6"
	pool := &outport.TransactionPool{
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString([]byte("h1")),
				Log: &transaction.Log{
					Address: decodeAddress(address1),
					Events: []*transaction.Event{
						{
							Address:    decodeAddress(address1),
							Identifier: []byte("issueSemiFungible"),
							Topics:     [][]byte{[]byte("SSSS-abcd"), []byte("semi-token"), []byte("SSSS"), []byte(core.SemiFungibleESDT), big.NewInt(18).Bytes()},
						},
						nil,
					},
				},
			},
		},
	}

	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	ids := []string{"SSSS-abcd"}
	genericResponse := &GenericResponse{}
	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi.json"), string(genericResponse.Docs[0].Source))

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.ESDTsIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi.json"), string(genericResponse.Docs[0].Source))

	// transfer ownership
	pool = &outport.TransactionPool{
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString([]byte("h1")),
				Log: &transaction.Log{
					Address: decodeAddress(address1),
					Events: []*transaction.Event{
						{
							Address:    decodeAddress(address1),
							Identifier: []byte("transferOwnership"),
							Topics:     [][]byte{[]byte("SSSS-abcd"), []byte("semi-token"), []byte("SSSS"), []byte(core.SemiFungibleESDT), decodeAddress(address2)},
						},
						nil,
					},
				},
			},
		},
	}

	header.TimeStamp = 10000
	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi-after-transfer-ownership.json"), string(genericResponse.Docs[0].Source))

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.ESDTsIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi-after-transfer-ownership.json"), string(genericResponse.Docs[0].Source))

	// index the same block again: the new owner should be kept only once in the owners history
	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi-after-transfer-ownership.json"), string(genericResponse.Docs[0].Source))

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.ESDTsIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi-after-transfer-ownership.json"), string(genericResponse.Docs[0].Source))

	// do pause
	pool = &outport.TransactionPool{
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString([]byte("h1")),
				Log: &transaction.Log{
					Address: decodeAddress(address1),
					Events: []*transaction.Event{
						{
							Address:    decodeAddress(address1),
							Identifier: []byte("ESDTPause"),
							Topics:     [][]byte{[]byte("SSSS-abcd")},
						},
						nil,
					},
				},
			},
		},
	}

	header.TimeStamp = 10000
	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi-after-pause.json"), string(genericResponse.Docs[0].Source))

	// do unPause
	pool = &outport.TransactionPool{
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString([]byte("h1")),
				Log: &transaction.Log{
					Address: decodeAddress(address1),
					Events: []*transaction.Event{
						{
							Address:    decodeAddress(address1),
							Identifier: []byte("ESDTUnPause"),
							Topics:     [][]byte{[]byte("SSSS-abcd")},
						},
						nil,
					},
				},
			},
		},
	}

	header.TimeStamp = 10000
	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
	require.Nil(t, err)
	require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-semi-after-un-pause.json"), string(genericResponse.Docs[0].Source))
}

func TestIssueTokenAndTransferOwnershipMoreTimesInTheSameBlock(t *testing.T) {
	setLogLevelDebug()

	esClient, err := createESClient(esURL)
	require.Nil(t, err)

	esProc, err := CreateElasticProcessor(esClient)
	require.Nil(t, err)

	body := &dataBlock.Body{}
	header := &dataBlock.Header{
		Round:     50,
		TimeStamp: 5040,
		ShardID:   core.MetachainShardId,
	}

	address1 := "erd1v7e552pz9py4hv6raan0c4jflez3e6csdmzcgrncg0qrnk4tywvsqx0h5j"
	address2 := "erd1acjlnuhkd8773sqhmw85r0ur4lcyuqgm0n69h9ttxh0gwxtuuzxq4lckh6"
	pool := &outport.TransactionPool{
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString([]byte("h1")),
				Log: &transaction.Log{
					Address: decodeAddress(address1),
					Events: []*transaction.Event{
						{
							Address:    decodeAddress(address1),
							Identifier: []byte("issueSemiFungible"),
							Topics:     [][]byte{[]byte("OWNR-abcd"), []byte("owner-token"), []byte("OWNR"), []byte(core.SemiFungibleESDT), big.NewInt(18).Bytes()},
						},
						nil,
					},
				},
			},
		},
	}

	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	transferOwnershipLog := func(txHash string, currentOwner string, newOwner string) *transaction.LogData {
		return &transaction.LogData{
			TxHash: hex.EncodeToString([]byte(txHash)),
			Log: &transaction.Log{
				Address: decodeAddress(currentOwner),
				Events: []*transaction.Event{
					{
						Address:    decodeAddress(currentOwner),
						Identifier: []byte("transferOwnership"),
						Topics:     [][]byte{[]byte("OWNR-abcd"), []byte("owner-token"), []byte("OWNR"), []byte(core.SemiFungibleESDT), decodeAddress(newOwner)},
					},
				},
			},
		}
	}

	// the ownership is transferred address1 -> address2 -> address1 -> address2 in the same block,
	// so all the new entries in the owners history have the same timestamp
	pool = &outport.TransactionPool{
		Logs: []*transaction.LogData{
			transferOwnershipLog("h2", address1, address2),
			transferOwnershipLog("h3", address2, address1),
			transferOwnershipLog("h4", address1, address2),
		},
	}

	header.TimeStamp = 10000
	ids := []string{"OWNR-abcd"}
	genericResponse := &GenericResponse{}
	// index the same block twice: every transfer should be kept exactly once in the owners history
	for i := 0; i < 2; i++ {
		err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
		require.Nil(t, err)

		err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
		require.Nil(t, err)
		require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-after-more-transfer-ownership-same-block.json"), string(genericResponse.Docs[0].Source))

		err = esClient.DoMultiGet(context.Background(), ids, indexerdata.ESDTsIndex, true, genericResponse)
		require.Nil(t, err)
		require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-after-more-transfer-ownership-same-block.json"), string(genericResponse.Docs[0].Source))
	}
}

func TestIssueTokenAndTransferOwnershipBackToIssuerInTheSameBlock(t *testing.T) {
	setLogLevelDebug()

	esClient, err := createESClient(esURL)
	require.Nil(t, err)

	esProc, err := CreateElasticProcessor(esClient)
	require.Nil(t, err)

	body := &dataBlock.Body{}
	header := &dataBlock.Header{
		Round:     50,
		TimeStamp: 5040,
		ShardID:   core.MetachainShardId,
	}

	address1 := "erd1v7e552pz9py4hv6raan0c4jflez3e6csdmzcgrncg0qrnk4tywvsqx0h5j"
	address2 := "erd1acjlnuhkd8773sqhmw85r0ur4lcyuqgm0n69h9ttxh0gwxtuuzxq4lckh6"
	transferOwnershipLog := func(txHash string, currentOwner string, newOwner string) *transaction.LogData {
		return &transaction.LogData{
			TxHash: hex.EncodeToString([]byte(txHash)),
			Log: &transaction.Log{
				Address: decodeAddress(currentOwner),
				Events: []*transaction.Event{
					{
						Address:    decodeAddress(currentOwner),
						Identifier: []byte("transferOwnership"),
						Topics:     [][]byte{[]byte("BACK-abcd"), []byte("back-token"), []byte("BACK"), []byte(core.SemiFungibleESDT), decodeAddress(newOwner)},
					},
				},
			},
		}
	}

	// the token is issued and the ownership is transferred address1 -> address2 -> address1 in the same block:
	// the issuance entry and the last transfer have the same owner and timestamp, but both of them should be kept
	pool := &outport.TransactionPool{
		Logs: []*transaction.LogData{
			{
				TxHash: hex.EncodeToString([]byte("h1")),
				Log: &transaction.Log{
					Address: decodeAddress(address1),
					Events: []*transaction.Event{
						{
							Address:    decodeAddress(address1),
							Identifier: []byte("issueSemiFungible"),
							Topics:     [][]byte{[]byte("BACK-abcd"), []byte("back-token"), []byte("BACK"), []byte(core.SemiFungibleESDT), big.NewInt(18).Bytes()},
						},
					},
				},
			},
			transferOwnershipLog("h2", address1, address2),
			transferOwnershipLog("h3", address2, address1),
		},
	}

	ids := []string{"BACK-abcd"}
	genericResponse := &GenericResponse{}
	// index the same block twice: the history should be the same after each indexing
	for i := 0; i < 2; i++ {
		err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
		require.Nil(t, err)

		err = esClient.DoMultiGet(context.Background(), ids, indexerdata.TokensIndex, true, genericResponse)
		require.Nil(t, err)
		require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-after-transfer-ownership-back-to-issuer.json"), string(genericResponse.Docs[0].Source))

		err = esClient.DoMultiGet(context.Background(), ids, indexerdata.ESDTsIndex, true, genericResponse)
		require.Nil(t, err)
		require.JSONEq(t, readExpectedResult("./testdata/issueToken/token-after-transfer-ownership-back-to-issuer.json"), string(genericResponse.Docs[0].Source))
	}
}

func TestTransferOwnershipBackToIssuerReplayOverLegacyDocument(t *testing.T) {
	setLogLevelDebug()

	esClient, err := createESClient(esURL)
	require.Nil(t, err)

	esProc, err := CreateElasticProcessor(esClient)
	require.Nil(t, err)

	address1 := "erd1v7e552pz9py4hv6raan0c4jflez3e6csdmzcgrncg0qrnk4tywvsqx0h5j"
	address2 := "erd1acjlnuhkd8773sqhmw85r0ur4lcyuqgm0n69h9ttxh0gwxtuuzxq4lckh6"

	// a document indexed before the transaction hash was stored in the owners history: the token was issued and
	// the ownership was transferred address1 -> address2 -> address1 in the same block, so all the entries have
	// the same timestamp and none of them has a transaction hash
	legacyDocument := fmt.Sprintf(`{"name":"legacy-token","ticker":"LGCY","token":"LGCY-abcd","issuer":"%s","currentOwner":"%s",`+
		`"type":"SemiFungibleESDT","timestamp":5040,"timestampMs":5040000,"numDecimals":18,"ownersHistory":[`+
		`{"address":"%s","timestamp":5040,"timestampMs":5040000},`+
		`{"address":"%s","timestamp":5040,"timestampMs":5040000},`+
		`{"address":"%s","timestamp":5040,"timestampMs":5040000}]}`,
		address1, address1, address1, address2, address1)
	for _, index := range []string{indexerdata.TokensIndex, indexerdata.ESDTsIndex} {
		bulk := bytes.NewBufferString(fmt.Sprintf("{\"index\":{\"_index\":\"%s\",\"_id\":\"LGCY-abcd\"}}\n%s\n", index, legacyDocument))
		require.Nil(t, esClient.DoBulkRequest(context.Background(), bulk, ""))
	}

	transferOwnershipLog := func(txHash string, currentOwner string, newOwner string) *transaction.LogData {
		return &transaction.LogData{
			TxHash: hex.EncodeToString([]byte(txHash)),
			Log: &transaction.Log{
				Address: decodeAddress(currentOwner),
				Events: []*transaction.Event{
					{
						Address:    decodeAddress(currentOwner),
						Identifier: []byte("transferOwnership"),
						Topics:     [][]byte{[]byte("LGCY-abcd"), []byte("legacy-token"), []byte("LGCY"), []byte(core.SemiFungibleESDT), decodeAddress(newOwner)},
					},
				},
			},
		}
	}

	// the transfers of the block are indexed again: the legacy transfer entries are replaced, the issuance entry is kept
	body := &dataBlock.Body{}
	header := &dataBlock.Header{
		Round:     50,
		TimeStamp: 5040,
		ShardID:   core.MetachainShardId,
	}
	pool := &outport.TransactionPool{
		Logs: []*transaction.LogData{
			transferOwnershipLog("h2", address1, address2),
			transferOwnershipLog("h3", address2, address1),
		},
	}
	err = esProc.SaveTransactions(createOutportBlockWithHeader(body, header, pool, nil, testNumOfShards))
	require.Nil(t, err)

	type ownerEntry struct {
		TxHash  string `json:"txHash"`
		Address string `json:"address"`
	}
	type tokenDocument struct {
		OwnersHistory []ownerEntry `json:"ownersHistory"`
	}
	expected := []ownerEntry{
		{Address: address1},
		{TxHash: hex.EncodeToString([]byte("h2")), Address: address2},
		{TxHash: hex.EncodeToString([]byte("h3")), Address: address1},
	}

	ids := []string{"LGCY-abcd"}
	for _, index := range []string{indexerdata.TokensIndex, indexerdata.ESDTsIndex} {
		genericResponse := &GenericResponse{}
		err = esClient.DoMultiGet(context.Background(), ids, index, true, genericResponse)
		require.Nil(t, err)

		document := &tokenDocument{}
		require.Nil(t, json.Unmarshal(genericResponse.Docs[0].Source, document))
		require.Equal(t, expected, document.OwnersHistory)
	}
}
