package converters

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/multiversx/mx-chain-core-go/data/alteredAccount"
	"github.com/multiversx/mx-chain-es-indexer-go/data"
)

const (
	maxIndexedNFTURIs = 256

	ipfsURL            = "https://ipfs.io/ipfs/"
	ipfsNoSecurePrefix = "ipfs://"
	dwebPrefixURL      = "https://dweb.link/ipfs"

	pinataCloud = ".pinata.cloud/ipfs"
	secureURL   = "https://"
)

// PrepareTokenMetaData will prepare the token metadata in a friendly format for database
func PrepareTokenMetaData(tokenMetadata *alteredAccount.TokenMetaData) *data.TokenMetaData {
	if tokenMetadata == nil {
		return nil
	}

	uris := prepareNFTURIs(tokenMetadata.URIs)

	tags := ExtractTagsFromAttributes(tokenMetadata.Attributes)
	attributes := TruncateFieldIfExceedsMaxLengthBase64(string(tokenMetadata.Attributes))
	return &data.TokenMetaData{
		Name:               TruncateFieldIfExceedsMaxLength(tokenMetadata.Name),
		Creator:            tokenMetadata.Creator,
		Royalties:          tokenMetadata.Royalties,
		Hash:               truncateHash(tokenMetadata.Hash),
		URIs:               uris,
		Attributes:         []byte(attributes),
		Tags:               TruncateSliceElementsIfExceedsMaxLength(tags),
		MetaData:           ExtractMetaDataFromAttributes(tokenMetadata.Attributes),
		NonEmptyURIs:       nonEmptyURIs(uris),
		WhiteListedStorage: whiteListedStorage(uris),
	}
}

func prepareNFTURIs(uris [][]byte) [][]byte {
	var result [][]byte
	seen := make(map[string]struct{})
	for _, uri := range uris {
		normalized := TruncateFieldIfExceedsMaxLengthBase64(string(uri))
		if _, exists := seen[normalized]; exists {
			continue
		}

		seen[normalized] = struct{}{}
		result = append(result, []byte(normalized))
		if len(result) == maxIndexedNFTURIs {
			break
		}
	}

	return result
}

// the hash is indexed base64 encoded, in a keyword field, the same as the attributes and the URIs
func truncateHash(hash []byte) []byte {
	if len(hash) > data.MaxKeywordFieldLengthBeforeBase64Encoding {
		return hash[:data.MaxKeywordFieldLengthBeforeBase64Encoding]
	}

	return hash
}

func nonEmptyURIs(uris [][]byte) bool {
	for _, uri := range uris {
		if len(uri) > 0 {
			return true
		}
	}

	return false
}

func whiteListedStorage(uris [][]byte) bool {
	if len(uris) == 0 {
		return false
	}

	uri := string(uris[0])

	whiteListed := strings.HasPrefix(string(uris[0]), ipfsURL)
	whiteListed = whiteListed || strings.HasPrefix(uri, ipfsNoSecurePrefix)
	whiteListed = whiteListed || strings.HasPrefix(uri, dwebPrefixURL)
	whiteListed = whiteListed || (strings.Contains(uri, pinataCloud) && strings.HasPrefix(uri, secureURL))

	return whiteListed
}

// PrepareNFTUpdateData will prepare nfts update data
func PrepareNFTUpdateData(buffSlice *data.BufferSlice, updateNFTData []*data.NFTDataUpdate, isAccountsESDTIndex bool, index string) error {
	for _, nftUpdate := range updateNFTData {
		id := nftUpdate.Identifier
		if isAccountsESDTIndex {
			id = fmt.Sprintf("%s-%s", nftUpdate.Address, nftUpdate.Identifier)
		}

		metaData := []byte(fmt.Sprintf(`{"update":{ "_index":"%s","_id":"%s"}}%s`, index, JsonEscape(id), "\n"))
		freezeOrUnfreezeTokenIndex := (nftUpdate.Freeze || nftUpdate.UnFreeze) && !isAccountsESDTIndex
		if freezeOrUnfreezeTokenIndex {
			err := buffSlice.PutData(metaData, prepareSerializeDataForFreezeAndUnFreeze(nftUpdate))
			if err != nil {
				return err
			}
			continue
		}
		pauseOrUnPauseTokenIndex := (nftUpdate.Pause || nftUpdate.UnPause) && !isAccountsESDTIndex
		if pauseOrUnPauseTokenIndex {
			err := buffSlice.PutData(metaData, prepareSerializedDataForPauseAndUnPause(nftUpdate))
			if err != nil {
				return err
			}

			continue
		}
		if nftUpdate.NewMetaData != nil {
			serializedData, err := prepareSerializedDataForMetaDataRecreate(nftUpdate)
			if err != nil {
				return err
			}
			err = buffSlice.PutData(metaData, serializedData)
			if err != nil {
				return err
			}

			continue
		}

		if nftUpdate.NewCreator != "" {
			err := buffSlice.PutData(metaData, prepareSerializeDataForNewCreator(nftUpdate))
			if err != nil {
				return err
			}

			continue
		}
		if nftUpdate.NewRoyalties.HasValue {
			err := buffSlice.PutData(metaData, prepareSerializeDataForNewRoyalties(nftUpdate))
			if err != nil {
				return err
			}

			continue
		}

		truncatedAttributes := TruncateFieldIfExceedsMaxLengthBase64(string(nftUpdate.NewAttributes))
		base64Attr := base64.StdEncoding.EncodeToString([]byte(truncatedAttributes))
		newTags := TruncateSliceElementsIfExceedsMaxLength(ExtractTagsFromAttributes(nftUpdate.NewAttributes))
		newMetadata := ExtractMetaDataFromAttributes(nftUpdate.NewAttributes)

		marshalizedTags, errM := json.Marshal(newTags)
		if errM != nil {
			return errM
		}

		codeToExecute := `
			if (ctx._source.containsKey('data')) {
				ctx._source.data.attributes = params.attributes;
				if (!params.metadata.isEmpty() ) {
					ctx._source.data.metadata = params.metadata
				} else {
					if (ctx._source.data.containsKey('metadata')) {
						ctx._source.data.remove('metadata')
					}
				}
				if (params.tags != null) {
					ctx._source.data.tags = params.tags
				} else {
					if (ctx._source.data.containsKey('tags')) {
						ctx._source.data.remove('tags')
					}
				}
			}
`
		serializedData := []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"attributes": "%s", "metadata": "%s", "tags": %s}}, "upsert": {}}`,
			FormatPainlessSource(codeToExecute), base64Attr, JsonEscape(newMetadata), marshalizedTags),
		)
		if len(nftUpdate.URIsToAdd) != 0 {
			uris := prepareNFTURIs(nftUpdate.URIsToAdd)
			marshalizedURIS, err := json.Marshal(uris)
			if err != nil {
				return err
			}

			codeToExecute = `
				if (ctx._source.data != null) {
					Set uniqueURIs = new LinkedHashSet();
					if (!params.set && ctx._source.data.uris != null) {
						uniqueURIs.addAll(ctx._source.data.uris);
					}
					uniqueURIs.addAll(params.uris);

					List uris = new ArrayList();
					boolean nonEmptyURIs = false;
					for (String uri : uniqueURIs) {
						uris.add(uri);
						nonEmptyURIs = nonEmptyURIs || !uri.isEmpty();
						if (uris.size() == params.limit) {
							break;
						}
					}
					ctx._source.data.uris = uris;
					ctx._source.data.nonEmptyURIs = nonEmptyURIs;
				}
`
			serializedData = []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"uris": %s, "set":%t, "limit":%d}},"upsert": {}}`, FormatPainlessSource(codeToExecute), marshalizedURIS, nftUpdate.SetURIs, maxIndexedNFTURIs))
		}

		err := buffSlice.PutData(metaData, serializedData)
		if err != nil {
			return err
		}
	}

	return nil
}

func prepareSerializeDataForFreezeAndUnFreeze(nftUpdateData *data.NFTDataUpdate) []byte {
	frozen := nftUpdateData.Freeze
	codeToExecute := `
			ctx._source.frozen = params.frozen
`
	serializedData := []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"frozen": %t}}, "upsert": {}}`,
		FormatPainlessSource(codeToExecute), frozen),
	)

	return serializedData
}

func prepareSerializedDataForPauseAndUnPause(nftUpdateData *data.NFTDataUpdate) []byte {
	paused := nftUpdateData.Pause
	codeToExecute := `
			ctx._source.paused = params.paused
`
	serializedData := []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"paused": %t}}, "upsert": {}}`,
		FormatPainlessSource(codeToExecute), paused),
	)

	return serializedData
}

func prepareSerializedDataForMetaDataRecreate(nftUpdateData *data.NFTDataUpdate) ([]byte, error) {
	tokenMetaDataBytes, err := json.Marshal(nftUpdateData.NewMetaData)
	if err != nil {
		return nil, err
	}

	codeToExecute := `
			ctx._source.data = params.metaData;
`
	serializedData := []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"metaData": %s}}, "upsert": {}}`,
		FormatPainlessSource(codeToExecute), tokenMetaDataBytes),
	)

	return serializedData, nil
}

func prepareSerializeDataForNewRoyalties(nftUpdateData *data.NFTDataUpdate) []byte {
	codeToExecute := `
			if (ctx._source.containsKey('data')) {
				ctx._source.data.royalties = params.royalties;
			}
`
	serializedData := []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"royalties": %d}}, "upsert": {}}`,
		FormatPainlessSource(codeToExecute), nftUpdateData.NewRoyalties.Value),
	)

	return serializedData
}

func prepareSerializeDataForNewCreator(nftUpdateData *data.NFTDataUpdate) []byte {
	codeToExecute := `
			if (ctx._source.containsKey('data')) {
				ctx._source.data.creator = params.creator;
			}
`
	serializedData := []byte(fmt.Sprintf(`{"script": {"source": "%s","lang": "painless","params": {"creator": "%s"}}, "upsert": {}}`,
		FormatPainlessSource(codeToExecute), JsonEscape(nftUpdateData.NewCreator)),
	)

	return serializedData
}
