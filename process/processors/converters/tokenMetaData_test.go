package converters

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/multiversx/mx-chain-core-go/data/alteredAccount"
	"github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/stretchr/testify/require"
)

func TestPrepareTokenMetaData(t *testing.T) {
	t.Parallel()

	require.Nil(t, PrepareTokenMetaData(nil))

	expectedTokenMetaData := &data.TokenMetaData{
		Name:               "token",
		Creator:            "creator",
		Royalties:          0,
		Hash:               []byte("hash"),
		URIs:               [][]byte{[]byte("https://ipfs.io/ipfs/something"), []byte("uri")},
		Attributes:         []byte("tags:test,free,fun;description:This is a test description for an awesome nft;metadata:metadata-test"),
		Tags:               []string{"test", "free", "fun"},
		MetaData:           "metadata-test",
		NonEmptyURIs:       true,
		WhiteListedStorage: true,
	}

	result := PrepareTokenMetaData(&alteredAccount.TokenMetaData{
		Nonce:      2,
		Name:       "token",
		Creator:    "creator",
		Royalties:  0,
		Hash:       []byte("hash"),
		URIs:       [][]byte{[]byte(ipfsURL + "something"), []byte("uri")},
		Attributes: []byte("tags:test,free,fun;description:This is a test description for an awesome nft;metadata:metadata-test"),
	})

	require.Equal(t, expectedTokenMetaData, result)
}

func TestPrepareTokenMetaData_AllKeywordValuesShouldFitInTheIndex(t *testing.T) {
	t.Parallel()

	// a keyword value bigger than 32766 bytes is rejected by Elasticsearch and the whole bulk request fails
	const maxKeywordLength = 32766

	invalidUTF8 := strings.Repeat("\xff", 11000)
	bigHash := []byte(strings.Repeat("h", 25000))
	result := PrepareTokenMetaData(&alteredAccount.TokenMetaData{
		Name:       invalidUTF8,
		Creator:    "creator",
		Hash:       bigHash,
		URIs:       [][]byte{[]byte(strings.Repeat("u", 25000))},
		Attributes: []byte("tags:" + invalidUTF8 + "," + invalidUTF8 + ";metadata:" + invalidUTF8),
	})

	require.Equal(t, data.MaxKeywordFieldLengthBeforeBase64Encoding, len(result.Hash))
	require.Equal(t, bigHash[:data.MaxKeywordFieldLengthBeforeBase64Encoding], result.Hash)
	require.Equal(t, data.MaxFieldLength, len(base64.StdEncoding.EncodeToString(result.Hash)))
	require.Len(t, result.Tags, 2)

	// check the values exactly as they are sent to the database
	serialized, err := json.Marshal(result)
	require.Nil(t, err)

	decoded := make(map[string]interface{})
	err = json.Unmarshal(serialized, &decoded)
	require.Nil(t, err)

	checkedValues := 0
	var checkValue func(field string, value interface{})
	checkValue = func(field string, value interface{}) {
		switch v := value.(type) {
		case string:
			require.LessOrEqual(t, len(v), maxKeywordLength, "field %s", field)
			checkedValues++
		case []interface{}:
			for _, element := range v {
				checkValue(field, element)
			}
		}
	}
	for field, value := range decoded {
		checkValue(field, value)
	}
	// name, creator, hash, 1 uri, 2 tags, attributes and metadata
	require.Equal(t, 8, checkedValues)
}

func TestPrepareTokenMetaDataCapsDistinctURIs(t *testing.T) {
	t.Parallel()

	raw := bytes.Repeat([]byte("a"), data.MaxKeywordFieldLengthBeforeBase64Encoding)
	uris := [][]byte{append(bytes.Clone(raw), 'b'), append(bytes.Clone(raw), 'c')}
	want := [][]byte{raw}
	for i := 0; i < maxIndexedNFTURIs; i++ {
		uri := []byte(strconv.Itoa(i))
		uris = append(uris, uri, uri)
		want = append(want, uri)
	}

	result := PrepareTokenMetaData(&alteredAccount.TokenMetaData{URIs: uris})
	require.Equal(t, want[:maxIndexedNFTURIs], result.URIs)
}

func TestPrepareNFTUpdateData(t *testing.T) {
	t.Parallel()

	buffSlice := data.NewBufferSlice(data.DefaultMaxBulkSize)

	nftUpdateData := []*data.NFTDataUpdate{
		{
			Identifier:    "MYTKN-abcd-01",
			NewAttributes: []byte("aaaa"),
		},
		{
			Identifier: "TOKEN-1234-1a",
			URIsToAdd:  [][]byte{[]byte("uri1"), []byte("uri2")},
		},
	}
	err := PrepareNFTUpdateData(buffSlice, nftUpdateData, false, "tokens")
	require.Nil(t, err)
	require.Equal(t, `{"update":{ "_index":"tokens","_id":"MYTKN-abcd-01"}}
{"script": {"source": "if (ctx._source.containsKey('data')) {ctx._source.data.attributes = params.attributes;if (!params.metadata.isEmpty() ) {ctx._source.data.metadata = params.metadata} else {if (ctx._source.data.containsKey('metadata')) {ctx._source.data.remove('metadata')}}if (params.tags != null) {ctx._source.data.tags = params.tags} else {if (ctx._source.data.containsKey('tags')) {ctx._source.data.remove('tags')}}}","lang": "painless","params": {"attributes": "YWFhYQ==", "metadata": "", "tags": null}}, "upsert": {}}
{"update":{ "_index":"tokens","_id":"TOKEN-1234-1a"}}
{"script": {"source": "if (ctx._source.data != null) {Set uniqueURIs = new LinkedHashSet();if (!params.set && ctx._source.data.uris != null) {uniqueURIs.addAll(ctx._source.data.uris);}uniqueURIs.addAll(params.uris);List uris = new ArrayList();boolean nonEmptyURIs = false;for (String uri : uniqueURIs) {uris.add(uri);nonEmptyURIs = nonEmptyURIs || !uri.isEmpty();if (uris.size() == params.limit) {break;}}ctx._source.data.uris = uris;ctx._source.data.nonEmptyURIs = nonEmptyURIs;}","lang": "painless","params": {"uris": ["dXJpMQ==","dXJpMg=="], "set":false, "limit":256}},"upsert": {}}
`, buffSlice.Buffers()[0].String())
}

func TestWhiteListedStorage(t *testing.T) {
	t.Parallel()

	uris := [][]byte{[]byte("https://my-test-nft.pinata.cloud/ipfs/aaaaaa")}
	require.True(t, whiteListedStorage(uris))

	uris = [][]byte{[]byte("ipfs://my-test-nft")}
	require.True(t, whiteListedStorage(uris))

	uris = [][]byte{[]byte("https://dweb.link/ipfs/my-test-nft")}
	require.True(t, whiteListedStorage(uris))

	uris = [][]byte{[]byte("http://dweb.link/ipfs/my-test-nft")}
	require.False(t, whiteListedStorage(uris))

	uris = [][]byte{[]byte("https://dwb.link/ipfs/my-test-nft")}
	require.False(t, whiteListedStorage(uris))
}
