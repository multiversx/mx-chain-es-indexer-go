package logsevents

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"

	"github.com/multiversx/mx-chain-es-indexer-go/data"
	"github.com/multiversx/mx-chain-es-indexer-go/process/elasticproc/converters"
)

// SerializeDelegators will serialize the provided delegators in a way that Elasticsearch expects a bulk request
func (lep *logsAndEventsProcessor) SerializeDelegators(delegators map[string]*data.Delegator, buffSlice *data.BufferSlice, index string) error {
	for _, delegator := range delegators {
		meta, serializedData, err := lep.prepareSerializedDelegator(delegator, index)
		if err != nil {
			return err
		}

		err = buffSlice.PutData(meta, serializedData)
		if err != nil {
			return err
		}
	}

	return nil
}

// PrepareDelegatorsQueryInCaseOfRevert will prepare the delegators query in case of revert
func (lep *logsAndEventsProcessor) PrepareDelegatorsQueryInCaseOfRevert(timestampMs uint64) *bytes.Buffer {
	codeToExecute := `
	if ( !ctx._source.containsKey('unDelegateInfo') ) { return } 
	if ( ctx._source.unDelegateInfo.length == 0 ) { return }
	ctx._source.unDelegateInfo.removeIf(info -> info.timestampMs.equals(params.timestampMs));
`

	query := fmt.Sprintf(`
	{
	  "query": {
		"match": {
		  "timestampMs": "%d"
		}
	  },
	  "script": {
		"source": "%s",
		"lang": "painless",
		"params": {"timestampMs": %d}
	  }
	}`, timestampMs, converters.FormatPainlessSource(codeToExecute), timestampMs)

	return bytes.NewBuffer([]byte(query))
}

func (lep *logsAndEventsProcessor) prepareSerializedDelegator(delegator *data.Delegator, index string) ([]byte, []byte, error) {
	id := lep.computeDelegatorID(delegator)
	if delegator.ShouldDelete {
		meta := []byte(fmt.Sprintf(`{ "delete" : { "_index": "%s", "_id" : "%s" } }%s`, index, converters.JsonEscape(id), "\n"))
		return meta, nil, nil
	}

	delegatorSerialized, errMarshal := json.Marshal(delegator)
	if errMarshal != nil {
		return nil, nil, errMarshal
	}

	meta := []byte(fmt.Sprintf(`{ "update" : { "_index":"%s", "_id" : "%s" } }%s`, index, converters.JsonEscape(id), "\n"))
	if len(delegator.UnDelegateInfo) > 0 || len(delegator.WithdrawFundIDs) > 0 {
		serializedData, err := prepareSerializedDataForFunds(delegator, delegatorSerialized)
		return meta, serializedData, err
	}

	return meta, prepareSerializedDataForDelegator(delegatorSerialized), nil
}

func prepareSerializedDataForDelegator(delegatorSerialized []byte) []byte {
	codeToExecute := `
		if ('create' == ctx.op) {
			ctx._source = params.delegator
		} else {
			ctx._source.activeStake = params.delegator.activeStake;
			ctx._source.activeStakeNum = params.delegator.activeStakeNum;
			ctx._source.timestamp = params.delegator.timestamp;
			ctx._source.timestampMs = params.delegator.timestampMs;
		}
`
	serializedDataStr := fmt.Sprintf(`{"scripted_upsert": true, "script": {`+
		`"source": "%s",`+
		`"lang": "painless",`+
		`"params": { "delegator": %s }},`+
		`"upsert": {}}`,
		converters.FormatPainlessSource(codeToExecute), string(delegatorSerialized),
	)

	return []byte(serializedDataStr)
}

func prepareSerializedDataForFunds(delegator *data.Delegator, delegatorSerialized []byte) ([]byte, error) {
	unDelegates := delegator.UnDelegateInfo
	if unDelegates == nil {
		unDelegates = make([]*data.UnDelegate, 0)
	}
	unDelegatesSerialized, err := json.Marshal(unDelegates)
	if err != nil {
		return nil, err
	}

	withdrawIds := delegator.WithdrawFundIDs
	if withdrawIds == nil {
		withdrawIds = make([]string, 0)
	}
	withdrawIdsSerialized, err := json.Marshal(withdrawIds)
	if err != nil {
		return nil, err
	}

	// the undelegations of a block do not have an identifier of their own (the delegation contract merges all the
	// undelegations of an epoch in the same fund, so more of them can have the same fund key, value and timestamp),
	// so the script replaces all the undelegations of the block: the script gives the same result if the same block
	// is indexed more than once and keeps all the undelegations of the block
	codeToExecute := `
		if ('create' == ctx.op) {
			ctx._source = params.delegator;
		} else {
			ctx._source.activeStake = params.delegator.activeStake;
			ctx._source.activeStakeNum = params.delegator.activeStakeNum;
			ctx._source.timestamp = params.delegator.timestamp;
			ctx._source.timestampMs = params.delegator.timestampMs;
		}
		if (params.unDelegates.size() > 0) {
			if (!ctx._source.containsKey('unDelegateInfo') || ctx._source.unDelegateInfo == null) {
				ctx._source.unDelegateInfo = new ArrayList();
			}
			ctx._source.unDelegateInfo.removeIf(info -> info.timestampMs == params.timestampMs);
			ctx._source.unDelegateInfo.addAll(params.unDelegates);
		}
		if (params.withdrawIds.size() > 0 && ctx._source.containsKey('unDelegateInfo') && ctx._source.unDelegateInfo != null) {
			ctx._source.unDelegateInfo.removeIf(info -> params.withdrawIds.contains(info.id));
			if (ctx._source.unDelegateInfo.size() == 0) {
				ctx._source.remove('unDelegateInfo');
			}
		}
`
	serializedDataStr := fmt.Sprintf(`{"scripted_upsert": true, "script": {`+
		`"source": "%s",`+
		`"lang": "painless",`+
		`"params": { "delegator": %s, "timestampMs": %d, "unDelegates": %s, "withdrawIds": %s }},`+
		`"upsert": {}}`,
		converters.FormatPainlessSource(codeToExecute), string(delegatorSerialized), delegator.TimestampMs, string(unDelegatesSerialized), string(withdrawIdsSerialized),
	)

	return []byte(serializedDataStr), nil
}

func (lep *logsAndEventsProcessor) computeDelegatorID(delegator *data.Delegator) string {
	delegatorContract := delegator.Address + delegator.Contract

	hashBytes := lep.hasher.Compute(delegatorContract)

	return base64.StdEncoding.EncodeToString(hashBytes)
}
