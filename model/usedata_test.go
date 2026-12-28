package model

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGetQuotaDataGroupByUserIncludesConsumeLogTokens(t *testing.T) {
	truncateTables(t)
	require.NoError(t, DB.Create(&[]QuotaData{
		{Username: "alice", ModelName: "model-a", CreatedAt: 3600, Count: 2, Quota: 100, TokenUsed: 40},
		{Username: "alice", ModelName: "model-b", CreatedAt: 3600, Count: 3, Quota: 50, TokenUsed: 60},
		{Username: "alice", ModelName: "model-a", CreatedAt: 7200, Count: 1, Quota: 25, TokenUsed: 17},
		{Username: "bob", ModelName: "model-a", CreatedAt: 3600, Count: 4, Quota: 200, TokenUsed: 30},
	}).Error)
	require.NoError(t, LOG_DB.Create(&[]Log{
		{Username: "alice", Type: LogTypeConsume, CreatedAt: 3601, PromptTokens: 10, CompletionTokens: 20},
		{Username: "alice", Type: LogTypeConsume, CreatedAt: 3699, PromptTokens: 5, CompletionTokens: 7},
		{Username: "alice", Type: LogTypeConsume, CreatedAt: 7200, PromptTokens: 8, CompletionTokens: 9},
		{Username: "alice", Type: LogTypeTopup, CreatedAt: 7100, PromptTokens: 100, CompletionTokens: 100},
		{Username: "alice", Type: LogTypeConsume, CreatedAt: 3599, PromptTokens: 100, CompletionTokens: 100},
		{Username: "carol", Type: LogTypeConsume, CreatedAt: 4000, PromptTokens: 3, CompletionTokens: 4},
	}).Error)

	rows, err := GetQuotaDataGroupByUser(3600, 7200)
	require.NoError(t, err)
	actual := make([]QuotaData, 0, len(rows))
	for _, row := range rows {
		actual = append(actual, *row)
	}
	assert.ElementsMatch(t, []QuotaData{
		{Username: "alice", CreatedAt: 3600, Count: 5, Quota: 150, TokenUsed: 100, PromptTokens: 15, CompletionTokens: 27, TotalTokens: 42},
		{Username: "alice", CreatedAt: 7200, Count: 1, Quota: 25, TokenUsed: 17, PromptTokens: 8, CompletionTokens: 9, TotalTokens: 17},
		{Username: "bob", CreatedAt: 3600, Count: 4, Quota: 200, TokenUsed: 30, TotalTokens: 30},
		{Username: "carol", CreatedAt: 3600, Count: 1, TokenUsed: 7, PromptTokens: 3, CompletionTokens: 4, TotalTokens: 7},
	}, actual)
}
