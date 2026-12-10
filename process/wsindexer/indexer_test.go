package wsindexer

import (
	"testing"

	"github.com/multiversx/mx-chain-core-go/data/outport"
	"github.com/multiversx/mx-chain-core-go/marshal"
	"github.com/multiversx/mx-chain-es-indexer-go/metrics"
	"github.com/stretchr/testify/require"
)

func TestProcessPayload_RecoversFromHandlerPanic(t *testing.T) {
	t.Parallel()

	statusMetrics := metrics.NewStatusMetrics()
	calls := 0
	payloadIndexer := &indexer{
		marshaller:    &marshal.JsonMarshalizer{},
		statusMetrics: statusMetrics,
		actions: map[string]func([]byte) error{
			outport.TopicSaveBlock: func([]byte) error {
				calls++
				if calls == 1 {
					panic("handler failed")
				}

				return nil
			},
		},
	}

	payload := []byte(`{"shardID":2}`)
	err := payloadIndexer.ProcessPayload(payload, outport.TopicSaveBlock, 1)
	require.ErrorContains(t, err, outport.TopicSaveBlock)
	require.ErrorContains(t, err, "handler failed")
	require.NoError(t, payloadIndexer.ProcessPayload(payload, outport.TopicSaveBlock, 1))

	shardMetrics := statusMetrics.GetMetrics()["save_block_2"]
	require.NotNil(t, shardMetrics)
	require.EqualValues(t, 2, shardMetrics.OperationsCount)
	require.EqualValues(t, 1, shardMetrics.TotalErrorsCount)
}
