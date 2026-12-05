package services_test

import (
	"context"
	"strings"
	"testing"

	"github.com/6022-labs/agentic-identity-directory/src/identity_directory_blockchain/services"
	"github.com/6022-labs/agentic-identity-directory/src/identity_directory_blockchain/settings"
	"github.com/6022-labs/agentic-identity-directory/tests/common_tests"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
	"go.uber.org/zap/zaptest/observer"
)

type WhenListingCreatedCollectionsTestingSuite struct {
	fixture *chainFixture
	sut     *services.AgentCollectionsManagerRequester
	stub    *rpcStub
	logs    *observer.ObservedLogs
}

func WhenListingCreatedCollectionsBeforeEach(t *testing.T) *WhenListingCreatedCollectionsTestingSuite {
	fixture := newChainFixture(t)
	return &WhenListingCreatedCollectionsTestingSuite{fixture: fixture, sut: fixture.agentCollectionsManagerRequester()}
}

// WhenListingCreatedCollectionsFromAFakeRpcBeforeEach points the suite at a fake RPC for node faults.
func WhenListingCreatedCollectionsFromAFakeRpcBeforeEach(
	t *testing.T,
	rateLimited int32,
) *WhenListingCreatedCollectionsTestingSuite {
	stub := newRateLimitedRpcStub(t, rateLimited, []map[string]any{})
	core, logs := observer.New(zapcore.WarnLevel)
	agentContractsSettings := &settings.AgentContractsSettings{stubChainId: {
		AgentCollectionsManager: common_tests.RandomEthAddress(),
		AgentEnsRegistry:        common_tests.RandomEthAddress(),
	}}
	sut, err := services.NewAgentCollectionsManagerRequester(
		zap.New(core), stub.ethClientFactory(t), stub.chainsSettings(), agentContractsSettings)
	require.NoError(t, err)
	return &WhenListingCreatedCollectionsTestingSuite{stub: stub, logs: logs, sut: sut}
}

func TestWhenListingCreatedCollections(t *testing.T) {
	t.Parallel()

	t.Run("Given the node rate limits the first call", func(t *testing.T) {
		t.Parallel()

		t.Run("Should retry, log the retry and return the collections", func(t *testing.T) {
			t.Parallel()
			suite := WhenListingCreatedCollectionsFromAFakeRpcBeforeEach(t, 1)

			addresses, err := suite.sut.ListCreatedCollections(context.Background(), stubChainId, 1, 10)

			require.NoError(t, err)
			assert.Empty(t, addresses)
			assert.Equal(t, int32(2), suite.stub.calls.Load())
			assert.Equal(t, 1, suite.logs.FilterMessage("rpc call failed, retrying").Len())
		})
	})

	t.Run("Given two collections created in the range", func(t *testing.T) {
		t.Parallel()

		t.Run("Should return their lowercase addresses in creation order", func(t *testing.T) {
			t.Parallel()

			suite := WhenListingCreatedCollectionsBeforeEach(t)
			fromBlock := suite.fixture.currentBlock()
			first, err := suite.fixture.stack.CreateCollection("scouts")
			suite.fixture.must(err)
			second, err := suite.fixture.stack.CreateCollection("traders")
			suite.fixture.must(err)

			addresses, err := suite.sut.ListCreatedCollections(
				context.Background(),
				anvilChainId,
				fromBlock,
				suite.fixture.currentBlock(),
			)

			require.NoError(t, err)
			assert.Equal(t, []string{strings.ToLower(first.Hex()), strings.ToLower(second.Hex())}, addresses)
		})
	})
}
