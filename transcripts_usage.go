package main

import (
	"encoding/json"
	"strconv"
	"strings"

	"agentload/internal/snapshot"
)

func captureTokenUsage(trace *snapshot.SessionTrace, line []byte) {
	if trace == nil || !jsonlLineLooksLikeTokenUsage(line) {
		return
	}
	var obj map[string]interface{}
	if err := json.Unmarshal(line, &obj); err != nil {
		return
	}
	if usage, ok := cumulativeTokenUsageFromJSONValue(obj); ok && !usage.Empty() {
		trace.TokenUsage.Max(usage)
		return
	}
	usage := tokenUsageFromJSONValue(obj)
	if usage.Empty() {
		return
	}
	trace.TokenUsage.Add(usage)
}

func jsonlLineLooksLikeTokenUsage(line []byte) bool {
	for _, key := range []string{
		"usage",
		"usage_metadata",
		"usageMetadata",
		"token_usage",
		"tokenUsage",
		"input_tokens",
		"output_tokens",
		"prompt_tokens",
		"completion_tokens",
		"total_tokens",
		"promptTokenCount",
		"candidatesTokenCount",
		"totalTokenCount",
	} {
		if jsonlLineContainsKey(line, key) {
			return true
		}
	}
	return false
}

func tokenUsageFromJSONValue(value interface{}) snapshot.TokenUsage {
	var out snapshot.TokenUsage
	collectTokenUsage(value, &out)
	return out
}

func cumulativeTokenUsageFromJSONValue(value interface{}) (snapshot.TokenUsage, bool) {
	var out snapshot.TokenUsage
	if collectCumulativeTokenUsage(value, &out) {
		return out, true
	}
	return snapshot.TokenUsage{}, false
}

func collectCumulativeTokenUsage(value interface{}, out *snapshot.TokenUsage) bool {
	switch v := value.(type) {
	case map[string]interface{}:
		if total, ok := mapFromKeys(v, "total_token_usage", "totalTokenUsage"); ok {
			if usage, found := directTokenUsage(total); found {
				out.Max(usage)
				return true
			}
		}
		found := false
		for key, child := range v {
			if shouldInspectTokenUsageChild(key) {
				found = collectCumulativeTokenUsage(child, out) || found
			}
		}
		return found
	case []interface{}:
		found := false
		for _, child := range v {
			found = collectCumulativeTokenUsage(child, out) || found
		}
		return found
	default:
		return false
	}
}

func collectTokenUsage(value interface{}, out *snapshot.TokenUsage) {
	switch v := value.(type) {
	case map[string]interface{}:
		if usage, ok := directTokenUsage(v); ok {
			out.Add(usage)
			return
		}
		for key, child := range v {
			if shouldInspectTokenUsageChild(key) {
				collectTokenUsage(child, out)
			}
		}
	case []interface{}:
		for _, child := range v {
			collectTokenUsage(child, out)
		}
	}
}

func shouldInspectTokenUsageChild(key string) bool {
	key = strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(strings.TrimSpace(key), "-", "_"), " ", "_"))
	if key == "" {
		return false
	}
	if strings.Contains(key, "usage") || strings.Contains(key, "token") {
		return true
	}
	switch key {
	// "params"/"update" reach grok's params.update.usage record.
	case "payload", "message", "response", "result", "metadata", "data", "output", "info", "params", "update":
		return true
	default:
		return false
	}
}

func directTokenUsage(obj map[string]interface{}) (snapshot.TokenUsage, bool) {
	var usage snapshot.TokenUsage
	found := false
	if value, ok := intFromKeys(obj, "input_tokens", "inputTokens", "prompt_tokens", "promptTokens", "promptTokenCount", "prompt_token_count"); ok {
		usage.InputTokens = value
		found = true
	}
	if value, ok := outputTokenCountFromMap(obj); ok {
		usage.OutputTokens = value
		found = true
	}
	if value, ok := intFromKeys(obj, "cache_creation_input_tokens", "cacheCreationInputTokens", "cache_creation_tokens", "cacheCreationTokens", "cache_write_input_tokens", "cacheWriteInputTokens"); ok {
		usage.CacheCreationInputTokens = value
		found = true
	}
	if value, ok := intFromKeys(obj, "cache_read_input_tokens", "cacheReadInputTokens", "cached_input_tokens", "cachedInputTokens", "cached_tokens", "cachedTokens", "cachedContentTokenCount", "cached_content_token_count"); ok {
		usage.CacheReadInputTokens = value
		found = true
	}
	if value, ok := intFromKeys(obj, "reasoning_output_tokens", "reasoningOutputTokens", "reasoning_tokens", "reasoningTokens", "thoughtsTokenCount", "thoughts_token_count"); ok {
		usage.ReasoningOutputTokens = value
		found = true
	}
	if value, ok := intFromKeys(obj, "total_tokens", "totalTokens", "totalTokenCount", "total_token_count"); ok {
		usage.TotalTokens = value
		found = true
	}
	if details, ok := mapFromKeys(obj, "prompt_tokens_details", "promptTokensDetails", "input_token_details", "inputTokenDetails"); ok {
		if value, ok := intFromKeys(details, "cached_tokens", "cachedTokens", "cache_read", "cacheRead", "cache_read_input_tokens", "cacheReadInputTokens"); ok {
			usage.CacheReadInputTokens += value
			found = true
		}
		if value, ok := intFromKeys(details, "cache_creation", "cacheCreation", "cache_creation_input_tokens", "cacheCreationInputTokens"); ok {
			usage.CacheCreationInputTokens += value
			found = true
		}
	}
	if details, ok := mapFromKeys(obj, "completion_tokens_details", "completionTokensDetails", "output_token_details", "outputTokenDetails"); ok {
		if value, ok := intFromKeys(details, "reasoning_tokens", "reasoningTokens", "reasoning_output_tokens", "reasoningOutputTokens"); ok {
			usage.ReasoningOutputTokens += value
			found = true
		}
	}
	if found && usage.TotalTokens == 0 {
		usage.TotalTokens = usage.DerivedTotal()
	}
	return usage, found
}

func outputTokenCountFromMap(obj map[string]interface{}) (int, bool) {
	return intFromKeys(
		obj,
		"output_tokens",
		"outputTokens",
		"completion_tokens",
		"completionTokens",
		"completionTokenCount",
		"completion_token_count",
		"candidatesTokenCount",
		"candidates_token_count",
		"response_tokens",
	)
}

func intFromKeys(obj map[string]interface{}, keys ...string) (int, bool) {
	for _, key := range keys {
		if value, ok := intFromValue(obj[key]); ok {
			return value, true
		}
	}
	return 0, false
}

func mapFromKeys(obj map[string]interface{}, keys ...string) (map[string]interface{}, bool) {
	for _, key := range keys {
		if value, ok := obj[key].(map[string]interface{}); ok {
			return value, true
		}
	}
	return nil, false
}

func intFromValue(value interface{}) (int, bool) {
	switch v := value.(type) {
	case float64:
		if v < 0 {
			return 0, false
		}
		return int(v), true
	case int:
		if v < 0 {
			return 0, false
		}
		return v, true
	case json.Number:
		parsed, err := strconv.Atoi(v.String())
		if err != nil || parsed < 0 {
			return 0, false
		}
		return parsed, true
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil || parsed < 0 {
			return 0, false
		}
		return parsed, true
	default:
		return 0, false
	}
}

func maxInt(a, b int) int {
	if b > a {
		return b
	}
	return a
}
