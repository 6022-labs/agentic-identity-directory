package services_test

import (
	"context"
	"math/big"
	"net/http"
	"strings"
	"testing"

	"github.com/6022-labs/agentic-identity-directory/src/identity_directory/models"
	"github.com/6022-labs/agentic-identity-directory/src/identity_directory_blockchain/abi"
	"github.com/6022-labs/agentic-identity-directory/src/identity_directory_blockchain/services"
	"github.com/6022-labs/agentic-identity-directory/tests/common_tests"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type WhenListingCollectionChangesTestingSuite struct {
	fixture *chainFixture
	sut     *services.AgentCollectionRequester
	stub    *rpcStub
	logs    *observer.ObservedLogs
}

func WhenListingCollectionChangesBeforeEach(t *testing.T) *WhenListingCollectionChangesTestingSuite {
	fixture := newChainFixture(t)
	return &WhenListingCollectionChangesTestingSuite{fixture: fixture, sut: fixture.agentCollectionRequester()}
}

// WhenListingCollectionChangesFromAFakeRpcBeforeEach points the suite at a fake RPC for node faults.
func WhenListingCollectionChangesFromAFakeRpcBeforeEach(
	t *testing.T,
	stub *rpcStub,
) *WhenListingCollectionChangesTestingSuite {
	core, observed := observer.New(zapcore.WarnLevel)
	sut, err := services.NewAgentCollectionRequester(zap.New(core), stub.ethClientFactory(t), stub.chainsSettings())
	require.NoError(t, err)
	return &WhenListingCollectionChangesTestingSuite{stub: stub, logs: observed, sut: sut}
}

func TestWhenListingCollectionChanges(t *testing.T) {
	t.Parallel()

	contractAbi, err := abi.AgentCollectionV1MetaData.GetAbi()
	require.NoError(t, err)
	collection := common_tests.RandomEthAddress()
	owner := common.BytesToHash(common_tests.RandomEthAddress().Bytes())

	t.Run("Given no collection", func(t *testing.T) {
		t.Parallel()

		t.Run("Should query nothing and return no change", func(t *testing.T) {
			t.Parallel()

			suite := WhenListingCollectionChangesBeforeEach(t)

			changes, err := suite.sut.ListChanges(
				context.Background(),
				anvilChainId,
				nil,
				0,
				suite.fixture.currentBlock(),
			)

			require.NoError(t, err)
			assert.Empty(t, changes.AgentRefs)
			assert.Empty(t, changes.CollectionAddresses)
		})
	})

	t.Run("Given agents minted, edited and transferred", func(t *testing.T) {
		t.Parallel()

		t.Run("Should return each touched agent and collection once", func(t *testing.T) {
			t.Parallel()

			suite := WhenListingCollectionChangesBeforeEach(t)
			collection, err := suite.fixture.stack.CreateCollection("scouts")
			suite.fixture.must(err)
			fromBlock := suite.fixture.currentBlock() + 1
			suite.fixture.must(suite.fixture.stack.MintAgent(collection, "first", common_tests.RandomEthAddress()))
			suite.fixture.must(suite.fixture.stack.MintAgent(collection, "second", common_tests.RandomEthAddress()))
			suite.fixture.must(suite.fixture.stack.SetAttribute(collection, 1, "mission", "scouting"))
			suite.fixture.must(suite.fixture.stack.Transfer(collection, 2, common_tests.RandomEthAddress()))
			suite.fixture.must(suite.fixture.stack.UpdateDescription(collection, "better scouts"))
			collectionAddress := strings.ToLower(collection.Hex())

			changes, err := suite.sut.ListChanges(
				context.Background(),
				anvilChainId,
				[]string{collectionAddress},
				fromBlock,
				suite.fixture.currentBlock(),
			)

			require.NoError(t, err)
			assert.Equal(t, []models.AgentRef{
				{CollectionAddress: collectionAddress, TokenId: "1"},
				{CollectionAddress: collectionAddress, TokenId: "2"},
			}, changes.AgentRefs)
			assert.Equal(t, []string{collectionAddress}, changes.CollectionAddresses)
		})
	})

	t.Run("Given more collections than one log query takes", func(t *testing.T) {
		t.Parallel()

		t.Run("Should query them in batches", func(t *testing.T) {
			t.Parallel()

			suite := WhenListingCollectionChangesBeforeEach(t)
			first, err := suite.fixture.stack.CreateCollection("scouts")
			suite.fixture.must(err)
			second, err := suite.fixture.stack.CreateCollection("traders")
			suite.fixture.must(err)
			fromBlock := suite.fixture.currentBlock() + 1
			suite.fixture.must(suite.fixture.stack.MintAgent(first, "scout", common_tests.RandomEthAddress()))
			suite.fixture.must(suite.fixture.stack.MintAgent(second, "trader", common_tests.RandomEthAddress()))
			addresses := []string{strings.ToLower(first.Hex()), strings.ToLower(second.Hex())}

			changes, err := suite.fixture.agentCollectionRequesterThrough(suite.fixture.rpcUrl, 1).
				ListChanges(context.Background(), anvilChainId, addresses, fromBlock, suite.fixture.currentBlock())

			require.NoError(t, err)
			assert.Len(t, changes.AgentRefs, 2)
		})
	})

	t.Run("Given a node that refuses large block ranges", func(t *testing.T) {
		t.Parallel()

		t.Run("Should split the range until the node answers", func(t *testing.T) {
			t.Parallel()

			suite := WhenListingCollectionChangesBeforeEach(t)
			collection, err := suite.fixture.stack.CreateCollection("scouts")
			suite.fixture.must(err)
			fromBlock := suite.fixture.currentBlock() + 1
			suite.fixture.must(suite.fixture.stack.MintAgent(collection, "first", common_tests.RandomEthAddress()))
			suite.fixture.must(suite.fixture.stack.MintAgent(collection, "second", common_tests.RandomEthAddress()))
			suite.fixture.must(suite.fixture.stack.MintAgent(collection, "third", common_tests.RandomEthAddress()))
			rpcUrl, refusals := suite.fixture.rangeRefusingRpcUrl(1)

			changes, err := suite.fixture.agentCollectionRequesterThrough(rpcUrl, 10).ListChanges(
				context.Background(),
				anvilChainId, []string{strings.ToLower(collection.Hex())}, fromBlock, suite.fixture.currentBlock())

			require.NoError(t, err)
			assert.Len(t, changes.AgentRefs, 3)
			assert.Positive(t, refusals.Load())
		})
	})

	t.Run("Given a node that caps the logs one query returns", func(t *testing.T) {
		t.Parallel()

		capped := func(call int32, _ string) rpcAnswer {
			if call == 1 {
				return rpcAnswer{
					err: map[string]any{"code": -32005, "message": "query returned more than 10000 results"},
				}
			}
			return rpcAnswer{result: []map[string]any{}}
		}

		t.Run("Should split the range at once instead of retrying it", func(t *testing.T) {
			t.Parallel()
			suite := WhenListingCollectionChangesFromAFakeRpcBeforeEach(t, newRpcStub(t, capped))

			_, err := suite.sut.ListChanges(
				context.Background(), stubChainId, []string{strings.ToLower(collection.Hex())}, 1, 10)

			require.NoError(t, err)
			assert.Equal(t, int32(3), suite.stub.calls.Load())
			assert.Zero(t, suite.logs.FilterMessage("rpc call failed, retrying").Len())
		})
	})

	t.Run("Given a node gateway that fails on a heavy range", func(t *testing.T) {
		t.Parallel()

		overloaded := func(call int32, _ string) rpcAnswer {
			if call == 1 {
				return rpcAnswer{status: http.StatusBadGateway}
			}
			return rpcAnswer{result: []map[string]any{}}
		}

		t.Run("Should split the range at once instead of retrying it", func(t *testing.T) {
			t.Parallel()
			suite := WhenListingCollectionChangesFromAFakeRpcBeforeEach(t, newRpcStub(t, overloaded))

			_, err := suite.sut.ListChanges(
				context.Background(), stubChainId, []string{strings.ToLower(collection.Hex())}, 1, 10)

			require.NoError(t, err)
			assert.Equal(t, int32(3), suite.stub.calls.Load())
			assert.Zero(t, suite.logs.FilterMessage("rpc call failed, retrying").Len())
		})
	})

	t.Run("Given a node that refuses a one-block query", func(t *testing.T) {
		t.Parallel()

		refusing := func(int32, string) rpcAnswer {
			return rpcAnswer{err: map[string]any{"code": -32601, "message": "the method eth_getLogs does not exist"}}
		}

		t.Run("Should fail without retrying", func(t *testing.T) {
			t.Parallel()
			suite := WhenListingCollectionChangesFromAFakeRpcBeforeEach(t, newRpcStub(t, refusing))

			_, err := suite.sut.ListChanges(
				context.Background(), stubChainId, []string{strings.ToLower(collection.Hex())}, 5, 5)

			assert.ErrorContains(t, err, "does not exist")
			assert.Equal(t, int32(1), suite.stub.calls.Load())
		})
	})

	t.Run("Given a log of a known event in another layout", func(t *testing.T) {
		t.Parallel()

		logs := collectionLogs{collection: collection}
		tokenId := func(value int64) []byte { return common.LeftPadBytes(big.NewInt(value).Bytes(), 32) }
		// An ERC-20 style Transfer: same topic, two indexed arguments instead of three.
		erc20Transfer := logs.entry(0, tokenId(1), contractAbi.Events["Transfer"].ID, owner, owner)
		minted := logs.entry(1, tokenId(7), contractAbi.Events["Minted"].ID, owner)

		t.Run("Should skip that log with a warning and keep the others", func(t *testing.T) {
			t.Parallel()
			suite := WhenListingCollectionChangesFromAFakeRpcBeforeEach(t,
				newRateLimitedRpcStub(t, 0, []map[string]any{erc20Transfer, minted}))

			changes, err := suite.sut.ListChanges(
				context.Background(), stubChainId, []string{strings.ToLower(collection.Hex())}, 1, 10)

			require.NoError(t, err)
			assert.Equal(t, []models.AgentRef{
				{CollectionAddress: strings.ToLower(collection.Hex()), TokenId: "7"},
			}, changes.AgentRefs)
			assert.Equal(t, 1, suite.logs.FilterMessage("skipping an unparsable collection log").Len())
		})
	})
}

// collectionLogs builds the eth_getLogs entries one collection emits.
type collectionLogs struct {
	collection common.Address
}

func (c collectionLogs) entry(logIndex int, data []byte, topics ...common.Hash) map[string]any {
	return map[string]any{
		"address":          c.collection.Hex(),
		"topics":           topics,
		"data":             hexutil.Encode(data),
		"blockNumber":      "0x5",
		"transactionHash":  common.Hash{1}.Hex(),
		"transactionIndex": "0x0",
		"blockHash":        common.Hash{2}.Hex(),
		"logIndex":         hexutil.EncodeUint64(uint64(logIndex)),
		"removed":          false,
	}
}
