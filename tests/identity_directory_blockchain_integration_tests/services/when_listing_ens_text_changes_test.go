package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/6022-labs/agentic-identity-directory/src/identity_directory/models"
	"github.com/6022-labs/agentic-identity-directory/src/identity_directory_blockchain/services"
	"github.com/6022-labs/agentic-identity-directory/src/identity_directory_blockchain/settings"
	"github.com/6022-labs/agentic-identity-directory/tests/common_tests"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type WhenListingEnsTextChangesTestingSuite struct {
	fixture *chainFixture
	sut     *services.AgentEnsRegistryRequester
	stub    *rpcStub
	logs    *observer.ObservedLogs
}

func WhenListingEnsTextChangesBeforeEach(t *testing.T) *WhenListingEnsTextChangesTestingSuite {
	fixture := newChainFixture(t)
	return &WhenListingEnsTextChangesTestingSuite{fixture: fixture, sut: fixture.agentEnsRegistryRequester()}
}

// WhenListingEnsTextChangesFromAFakeRpcBeforeEach points the suite at a fake RPC for node faults.
func WhenListingEnsTextChangesFromAFakeRpcBeforeEach(
	t *testing.T,
	rateLimited int32,
) *WhenListingEnsTextChangesTestingSuite {
	stub := newRateLimitedRpcStub(t, rateLimited, []map[string]any{})
	core, logs := observer.New(zapcore.WarnLevel)
	agentContractsSettings := &settings.AgentContractsSettings{stubChainId: {
		AgentCollectionsManager: common_tests.RandomEthAddress(),
		AgentEnsRegistry:        common_tests.RandomEthAddress(),
	}}
	sut, err := services.NewAgentEnsRegistryRequester(
		zap.New(core), stub.ethClientFactory(t), stub.chainsSettings(), agentContractsSettings)
	require.NoError(t, err)
	return &WhenListingEnsTextChangesTestingSuite{stub: stub, logs: logs, sut: sut}
}

func TestWhenListingEnsTextChanges(t *testing.T) {
	t.Parallel()

	t.Run("Given the node rate limits the first call", func(t *testing.T) {
		t.Parallel()

		t.Run("Should retry, log the retry and return the records", func(t *testing.T) {
			t.Parallel()
			suite := WhenListingEnsTextChangesFromAFakeRpcBeforeEach(t, 1)

			records, err := suite.sut.ListTextChanges(context.Background(), stubChainId, 1, 10)

			require.NoError(t, err)
			assert.Empty(t, records)
			assert.Equal(t, int32(2), suite.stub.calls.Load())
			assert.Equal(t, 1, suite.logs.FilterMessage("rpc call failed, retrying").Len())
		})
	})

	t.Run("Given an agent that published, set and cleared texts", func(t *testing.T) {
		t.Parallel()

		t.Run("Should return every change in log order", func(t *testing.T) {
			t.Parallel()

			suite := WhenListingEnsTextChangesBeforeEach(t)
			collection, err := suite.fixture.stack.CreateCollection("scouts")
			suite.fixture.must(err)
			suite.fixture.must(suite.fixture.stack.MintAgent(collection, "scout", common_tests.RandomEthAddress()))
			fromBlock := suite.fixture.currentBlock() + 1
			suite.fixture.must(suite.fixture.stack.PublishUrl(collection, 1, "https://scout.example"))
			suite.fixture.must(suite.fixture.stack.SetText(collection, 1, "com.github", "scout"))
			suite.fixture.must(suite.fixture.stack.SetText(collection, 1, "com.github", ""))
			collectionAddress := strings.ToLower(collection.Hex())

			records, err := suite.sut.ListTextChanges(
				context.Background(),
				anvilChainId,
				fromBlock,
				suite.fixture.currentBlock(),
			)

			require.NoError(t, err)
			record := func(key, value string) *models.AgentEnsRecord {
				return &models.AgentEnsRecord{
					ChainId: anvilChainId, CollectionAddress: collectionAddress, TokenId: "1", Key: key, Value: value,
				}
			}
			assert.Equal(t, []*models.AgentEnsRecord{
				record("url", "https://scout.example"),
				record("com.github", "scout"),
				record("com.github", ""),
			}, records)
		})
	})
}
