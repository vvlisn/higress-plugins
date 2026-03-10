package main

import (
	"encoding/json"
	"testing"

	"cluster-mcp-tool-rate-limit/config"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
)

var pluginConfig = func() json.RawMessage {
	data, _ := json.Marshal(map[string]interface{}{
		"rule_name":  "mcp-tool-limit",
		"match_path": "/mcp-server",
		"rules": []map[string]interface{}{
			{
				"by":               "header_and_tool",
				"header":           "x-obot-user",
				"tool":             "get_weather",
				"query_per_second": 5,
			},
			{
				"by":               "tool",
				"tool":             "search_docs",
				"query_per_minute": 100,
			},
			{
				"by":               "header",
				"header":           "x-obot-user",
				"query_per_minute": 20,
			},
		},
		"redis": map[string]interface{}{
			"service_name": "redis.static",
			"service_port": 6379,
		},
		"show_limit_quota_header": true,
	})
	return data
}()

func TestParseConfig(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfgAny, err := host.GetMatchConfig()
		require.NoError(t, err)

		cfg := cfgAny.(*config.ClusterMCPToolRateLimitConfig)
		require.Equal(t, "mcp-tool-limit", cfg.RuleName)
		require.Equal(t, "/mcp-server", cfg.MatchPath)
		require.Len(t, cfg.Rules, 3)
		require.Equal(t, config.RuleByHeaderAndTool, cfg.Rules[0].By)
		require.Equal(t, "x-obot-user", cfg.Rules[0].Header)
		require.Equal(t, config.RuleByTool, cfg.Rules[1].By)
		require.Equal(t, config.RuleByHeader, cfg.Rules[2].By)
		require.True(t, cfg.ShowLimitQuotaHeader)
	})
}

func TestNonMCPPathSkipsBody(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/other"}, {":method", "POST"}})
		require.Equal(t, types.ActionContinue, action)
	})
}

func TestHeaderAndToolRateLimitFlow(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server?tenant=a"}, {":method", "POST"}, {"content-type", "application/json"}, {"x-obot-user", "user-a"}})
		require.Equal(t, types.HeaderStopIteration, action)

		body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather","arguments":{"location":"Hangzhou"}}}`)
		action = host.CallOnHttpRequestBody(body)
		require.Equal(t, types.DataStopIterationAndWatermark, action)

		resp := test.CreateRedisRespArray([]interface{}{5, 1, 1})
		host.CallOnRedisCall(0, resp)

		action = host.CallOnHttpResponseHeaders([][2]string{{":status", "200"}, {"content-type", "application/json"}})
		require.Equal(t, types.ActionContinue, action)

		responseHeaders := host.GetResponseHeaders()
		require.True(t, test.HasHeader(responseHeaders, "x-ratelimit-limit"))
		require.True(t, test.HasHeader(responseHeaders, "x-ratelimit-remaining"))
	})
}

func TestToolOnlyRule(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}})
		require.Equal(t, types.HeaderStopIteration, action)

		body := []byte(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"search_docs","arguments":{}}}`)
		action = host.CallOnHttpRequestBody(body)
		require.Equal(t, types.DataStopIterationAndWatermark, action)

		resp := test.CreateRedisRespArray([]interface{}{100, 1, 60})
		host.CallOnRedisCall(0, resp)
	})
}

func TestHeaderOnlyRule(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}, {"x-obot-user", "user-a"}})
		require.Equal(t, types.HeaderStopIteration, action)

		body := []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"another_tool","arguments":{}}}`)
		action = host.CallOnHttpRequestBody(body)
		require.Equal(t, types.DataStopIterationAndWatermark, action)

		resp := test.CreateRedisRespArray([]interface{}{20, 1, 60})
		host.CallOnRedisCall(0, resp)
	})
}

func TestToolsListPassThrough(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}, {"x-obot-user", "user-a"}})
		require.Equal(t, types.HeaderStopIteration, action)

		body := []byte(`{"jsonrpc":"2.0","id":3,"method":"tools/list","params":{}}`)
		action = host.CallOnHttpRequestBody(body)
		require.Equal(t, types.ActionContinue, action)
		require.Nil(t, host.GetLocalResponse())
	})
}

func TestInvalidJSONPassThrough(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}, {"x-obot-user", "user-a"}})
		require.Equal(t, types.HeaderStopIteration, action)

		action = host.CallOnHttpRequestBody([]byte(`{"jsonrpc":`))
		require.Equal(t, types.ActionContinue, action)
	})
}

func TestBatchRequestPassThrough(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}, {"x-obot-user", "user-a"}})
		require.Equal(t, types.HeaderStopIteration, action)

		action = host.CallOnHttpRequestBody([]byte(`[{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather"}}]`))
		require.Equal(t, types.ActionContinue, action)
	})
}

func TestRateLimitExceeded(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}, {"x-obot-user", "user-a"}})
		require.Equal(t, types.HeaderStopIteration, action)

		body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather","arguments":{}}}`)
		action = host.CallOnHttpRequestBody(body)
		require.Equal(t, types.DataStopIterationAndWatermark, action)

		resp := test.CreateRedisRespArray([]interface{}{5, 6, 1})
		host.CallOnRedisCall(0, resp)

		localResponse := host.GetLocalResponse()
		require.NotNil(t, localResponse)
		require.Equal(t, uint32(429), localResponse.StatusCode)
		require.Contains(t, string(localResponse.Data), "Too many requests")
	})
}

func TestMissingHeaderFallsThrough(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		host, status := test.NewTestHost(pluginConfig)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		action := host.CallOnHttpRequestHeaders([][2]string{{":authority", "example.com"}, {":path", "/mcp-server"}, {":method", "POST"}})
		require.Equal(t, types.HeaderStopIteration, action)

		body := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_weather","arguments":{}}}`)
		action = host.CallOnHttpRequestBody(body)
		require.Equal(t, types.ActionContinue, action)
	})
}
