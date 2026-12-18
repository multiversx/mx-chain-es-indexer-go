package factory

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPrepareIndices(t *testing.T) {
	t.Parallel()

	available := []string{"index1", "index2"}
	disabled := []string{"index2", "index3"}

	res := prepareIndices(available, disabled)
	require.Equal(t, []string{"index1"}, res)

	available = []string{"index1", "index2"}
	disabled = []string{}

	res = prepareIndices(available, disabled)
	require.Equal(t, []string{"index1", "index2"}, res)
}

type closerStub struct {
	closeCalls int
	err        error
}

func (cs *closerStub) Send(_ []byte, _ string) error {
	return nil
}

func (cs *closerStub) Close() error {
	cs.closeCalls++
	return cs.err
}

func TestWsClientWithIndexer_CloseShouldCloseTheHostAndTheIndexer(t *testing.T) {
	t.Parallel()

	errHost := errors.New("host error")
	errIndexer := errors.New("indexer error")
	host := &closerStub{err: errHost}
	indexer := &closerStub{err: errIndexer}

	wsClient := &wsClientWithIndexer{WSClient: host, indexer: indexer}
	err := wsClient.Close()

	// the web socket host does not close the indexer when it is started in the client mode
	require.Equal(t, 1, host.closeCalls)
	require.Equal(t, 1, indexer.closeCalls)
	require.True(t, errors.Is(err, errHost))
	require.True(t, errors.Is(err, errIndexer))
}
