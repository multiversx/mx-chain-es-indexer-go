package logsevents

import (
	"bytes"
	"encoding/hex"
	"math/big"
	"strconv"
	"testing"

	"github.com/multiversx/mx-chain-core-go/core"
	"github.com/multiversx/mx-chain-core-go/core/pubkeyConverter"
	"github.com/multiversx/mx-chain-core-go/data/transaction"
	"github.com/multiversx/mx-chain-es-indexer-go/mock"
	"github.com/multiversx/mx-chain-es-indexer-go/process/elasticproc/tokeninfo"
	"github.com/stretchr/testify/require"
)

func TestEsdtPropertiesProcCreateRoleShouldWork(t *testing.T) {
	t.Parallel()

	esdtPropProc := newEsdtPropertiesProcessor(&mock.PubkeyConverterMock{})

	event := &transaction.Event{
		Address:    []byte("addr"),
		Identifier: []byte(core.BuiltInFunctionSetESDTRole),
		Topics:     [][]byte{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), big.NewInt(0).Bytes(), []byte(core.ESDTRoleNFTCreate)},
	}

	tokenRolesAndProperties := tokeninfo.NewTokenRolesAndProperties()
	esdtPropProc.processEvent(&argsProcessEvent{
		event:                   event,
		tokenRolesAndProperties: tokenRolesAndProperties,
	})

	expected := map[string][]*tokeninfo.RoleData{
		core.ESDTRoleNFTCreate: {
			{
				Token:   "MYTOKEN-abcd",
				Set:     true,
				Address: "61646472",
			},
		},
	}
	require.Equal(t, expected, tokenRolesAndProperties.GetRoles())
}

func TestEsdtPropertiesProcTransferCreateRole(t *testing.T) {
	t.Parallel()

	esdtPropProc := newEsdtPropertiesProcessor(&mock.PubkeyConverterMock{})

	event := &transaction.Event{
		Address:    []byte("addr"),
		Identifier: []byte(core.BuiltInFunctionESDTNFTCreateRoleTransfer),
		Topics:     [][]byte{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), big.NewInt(0).Bytes(), []byte(strconv.FormatBool(true))},
	}

	tokenRolesAndProperties := tokeninfo.NewTokenRolesAndProperties()
	esdtPropProc.processEvent(&argsProcessEvent{
		event:                   event,
		tokenRolesAndProperties: tokenRolesAndProperties,
	})

	expected := map[string][]*tokeninfo.RoleData{
		core.ESDTRoleNFTCreate: {
			{
				Token:   "MYTOKEN-abcd",
				Set:     true,
				Address: "61646472",
			},
		},
	}
	require.Equal(t, expected, tokenRolesAndProperties.GetRoles())
}

func newBech32PubkeyConverterForTest(t *testing.T) core.PubkeyConverter {
	conv, err := pubkeyConverter.NewBech32PubkeyConverter(32, "erd")
	require.Nil(t, err)

	return conv
}

func TestEsdtPropertiesProcUpgradeProperties(t *testing.T) {
	t.Parallel()

	esdtPropProc := newEsdtPropertiesProcessor(newBech32PubkeyConverterForTest(t))

	event := &transaction.Event{
		Address:    []byte("addr"),
		Identifier: []byte(upgradePropertiesEvent),
		Topics:     [][]byte{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), []byte("canMint"), []byte("true"), []byte("canBurn"), []byte("false")},
	}

	tokenRolesAndProperties := tokeninfo.NewTokenRolesAndProperties()
	esdtPropProc.processEvent(&argsProcessEvent{
		event:                   event,
		logAddress:              core.ESDTSCAddress,
		tokenRolesAndProperties: tokenRolesAndProperties,
	})

	expected := []*tokeninfo.PropertiesData{
		{
			Token: "MYTOKEN-abcd",
			Properties: map[string]bool{
				"canMint": true,
				"canBurn": false,
			},
		},
	}
	require.Equal(t, expected, tokenRolesAndProperties.GetAllTokensWithProperties())
}

func TestEsdtPropertiesProcUpgradePropertiesWithOtherAddressPrefix(t *testing.T) {
	t.Parallel()

	// the ESDT system smart contract is recognized whatever the address prefix of the converter is
	conv, err := pubkeyConverter.NewBech32PubkeyConverter(32, "test")
	require.Nil(t, err)
	esdtPropProc := newEsdtPropertiesProcessor(conv)

	event := &transaction.Event{
		Address:    []byte("addr"),
		Identifier: []byte(upgradePropertiesEvent),
		Topics:     [][]byte{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), []byte("canMint"), []byte("true")},
	}

	tokenRolesAndProperties := tokeninfo.NewTokenRolesAndProperties()
	esdtPropProc.processEvent(&argsProcessEvent{
		event:                   event,
		logAddress:              core.ESDTSCAddress,
		tokenRolesAndProperties: tokenRolesAndProperties,
	})

	expected := []*tokeninfo.PropertiesData{
		{
			Token: "MYTOKEN-abcd",
			Properties: map[string]bool{
				"canMint": true,
			},
		},
	}
	require.Equal(t, expected, tokenRolesAndProperties.GetAllTokensWithProperties())
}

func TestEsdtPropertiesProcUpgradePropertiesMalformedEventShouldNotPanic(t *testing.T) {
	t.Parallel()

	esdtPropProc := newEsdtPropertiesProcessor(newBech32PubkeyConverterForTest(t))

	// the properties should be pairs of name and value: the last property of these events has no value
	malformedTopics := [][][]byte{
		{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), []byte("canMint"), []byte("true"), []byte("canBurn")},
		{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), []byte("canMint"), []byte("true"), []byte("canBurn"), []byte("false"), []byte("canPause")},
	}

	for _, topics := range malformedTopics {
		event := &transaction.Event{
			Address:    []byte("addr"),
			Identifier: []byte(upgradePropertiesEvent),
			Topics:     topics,
		}

		tokenRolesAndProperties := tokeninfo.NewTokenRolesAndProperties()
		require.NotPanics(t, func() {
			res := esdtPropProc.processEvent(&argsProcessEvent{
				event:                   event,
				logAddress:              core.ESDTSCAddress,
				tokenRolesAndProperties: tokenRolesAndProperties,
			})
			require.True(t, res.processed)
		})

		// nothing is taken from a malformed event
		require.Empty(t, tokenRolesAndProperties.GetAllTokensWithProperties())
	}
}

func TestEsdtPropertiesProcUpgradePropertiesFromUserContractShouldBeIgnored(t *testing.T) {
	t.Parallel()

	esdtPropProc := newEsdtPropertiesProcessor(newBech32PubkeyConverterForTest(t))

	// a user contract can emit an event with the upgradeProperties identifier, but the transaction
	// that carries the log is addressed to that contract, not to the ESDT system smart contract
	contractAddr := bytes.Repeat([]byte{0x11}, 32)
	event := &transaction.Event{
		Address:    contractAddr,
		Identifier: []byte(upgradePropertiesEvent),
		Topics:     [][]byte{[]byte("MYTOKEN-abcd"), big.NewInt(0).Bytes(), []byte("canMint"), []byte("true")},
	}

	tokenRolesAndProperties := tokeninfo.NewTokenRolesAndProperties()
	res := esdtPropProc.processEvent(&argsProcessEvent{
		event:                   event,
		logAddress:              contractAddr,
		tokenRolesAndProperties: tokenRolesAndProperties,
	})

	require.True(t, res.processed)
	require.Empty(t, tokenRolesAndProperties.GetAllTokensWithProperties())
}

func TestCheckRolesBytes(t *testing.T) {
	t.Parallel()

	role1, _ := hex.DecodeString("01")
	role2, _ := hex.DecodeString("02")
	rolesBytes := [][]byte{role1, role2}
	require.False(t, checkRolesBytes(rolesBytes))

	role1 = []byte("ESDTRoleNFTCreate")
	rolesBytes = [][]byte{role1}
	require.True(t, checkRolesBytes(rolesBytes))
}
