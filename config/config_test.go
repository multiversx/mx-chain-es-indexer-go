package config

import (
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/stretchr/testify/require"
)

func TestClusterConfig_ShippedPreferencesFile(t *testing.T) {
	t.Parallel()

	cfg := ClusterConfig{}
	err := core.LoadTomlFile(&cfg, "../cmd/elasticindexer/config/prefs.toml")
	require.Nil(t, err)

	require.Equal(t, "http://localhost:9200", cfg.Config.ElasticCluster.URL)
}
