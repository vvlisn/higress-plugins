package main

import (
	"fmt"
	"strconv"
	"strings"

	"cluster-mcp-tool-rate-limit/config"
	"cluster-mcp-tool-rate-limit/util"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/gjson"
	"github.com/tidwall/resp"
)

func main() {}

func init() {
	wrapper.SetCtx(
		"cluster-mcp-tool-rate-limit",
		wrapper.ParseConfig(parseConfig),
		wrapper.ProcessRequestHeaders(onHttpRequestHeaders),
		wrapper.ProcessRequestBody(onHttpRequestBody),
		wrapper.ProcessResponseHeaders(onHttpResponseHeaders),
	)
}

const (
	RedisKeyPrefix                   = "higress-cluster-mcp-tool-rate-limit"
	ClusterToolRateLimitFormat       = RedisKeyPrefix + ":%s:tool:%d:%s"
	ClusterHeaderRateLimitFormat     = RedisKeyPrefix + ":%s:header:%s:%d:%s"
	ClusterHeaderToolRateLimitFormat = RedisKeyPrefix + ":%s:header_and_tool:%s:%d:%s:%s"
	FixedWindowScript                = `
		local key = KEYS[1]
		local threshold = tonumber(ARGV[1])
		local window = tonumber(ARGV[2])

		local current = tonumber(redis.call('get', key) or "0")

		if current > threshold then
			return {threshold, current, redis.call('ttl', key)}
		end

		current = redis.call('incr', key)
		if current == 1 then
			redis.call('expire', key, window)
		end

		return {threshold, current, redis.call('ttl', key)}
	`

	LimitContextKey          = "LimitContext"
	RateLimitLimitHeader     = "X-RateLimit-Limit"
	RateLimitRemainingHeader = "X-RateLimit-Remaining"
	RateLimitResetHeader     = "X-RateLimit-Reset"
	DefaultMaxBodyBytes      = 1024 * 1024
)

type LimitContext struct {
	count     int
	remaining int
	reset     int
}

func parseConfig(json gjson.Result, cfg *config.ClusterMCPToolRateLimitConfig) error {
	if err := config.InitRedisClusterClient(json, cfg); err != nil {
		return err
	}
	return config.ParseClusterMCPToolRateLimitConfig(json, cfg)
}

func onHttpRequestHeaders(ctx wrapper.HttpContext, cfg config.ClusterMCPToolRateLimitConfig) types.Action {
	ctx.DisableReroute()
	if !shouldInspectRequest(ctx, cfg) {
		ctx.DontReadRequestBody()
		return types.ActionContinue
	}
	ctx.SetRequestBodyBufferLimit(DefaultMaxBodyBytes)
	return types.HeaderStopIteration
}

func onHttpRequestBody(ctx wrapper.HttpContext, cfg config.ClusterMCPToolRateLimitConfig, body []byte) types.Action {
	if len(body) == 0 || util.IsJSONArray(body) {
		return types.ActionContinue
	}
	if !gjson.ValidBytes(body) {
		log.Debugf("cluster-mcp-tool-rate-limit: request body is not valid JSON")
		return types.ActionContinue
	}
	if gjson.GetBytes(body, "jsonrpc").String() == "" {
		return types.ActionContinue
	}
	if gjson.GetBytes(body, "method").String() != "tools/call" {
		return types.ActionContinue
	}

	toolName := gjson.GetBytes(body, "params.name").String()
	if toolName == "" {
		log.Debugf("cluster-mcp-tool-rate-limit: tools/call request without params.name")
		return types.ActionContinue
	}

	rule, limitKey := matchRuleAndBuildLimitKey(cfg, toolName)
	if rule == nil {
		return types.ActionContinue
	}
	keys := []interface{}{limitKey}
	args := []interface{}{rule.Count, rule.TimeWindow}
	err := cfg.RedisClient.Eval(FixedWindowScript, 1, keys, args, func(response resp.Value) {
		resultArray := response.Array()
		if len(resultArray) != 3 {
			log.Errorf("redis response parse error, response: %v", response)
			proxywasm.ResumeHttpRequest()
			return
		}

		threshold, current, ttl := resultArray[0].Integer(), resultArray[1].Integer(), resultArray[2].Integer()
		limitCtx := LimitContext{
			count:     threshold,
			remaining: threshold - current,
			reset:     ttl,
		}
		if current > threshold {
			rejected(cfg, limitCtx)
			return
		}

		ctx.SetContext(LimitContextKey, limitCtx)
		proxywasm.ResumeHttpRequest()
	})
	if err != nil {
		log.Errorf("redis call failed: %v", err)
		return types.ActionContinue
	}

	return types.DataStopIterationAndWatermark
}

func onHttpResponseHeaders(ctx wrapper.HttpContext, cfg config.ClusterMCPToolRateLimitConfig) types.Action {
	limitContext, ok := ctx.GetContext(LimitContextKey).(LimitContext)
	if !ok {
		return types.ActionContinue
	}
	if cfg.ShowLimitQuotaHeader {
		_ = proxywasm.ReplaceHttpResponseHeader(RateLimitLimitHeader, strconv.Itoa(limitContext.count))
		_ = proxywasm.ReplaceHttpResponseHeader(RateLimitRemainingHeader, strconv.Itoa(limitContext.remaining))
	}
	return types.ActionContinue
}

func shouldInspectRequest(ctx wrapper.HttpContext, cfg config.ClusterMCPToolRateLimitConfig) bool {
	if strings.ToUpper(ctx.Method()) != "POST" {
		return false
	}
	if !ctx.HasRequestBody() {
		return false
	}
	if cfg.MatchPath == "" {
		return true
	}
	return strings.HasPrefix(util.PathWithoutQuery(ctx.Path()), cfg.MatchPath)
}

func matchRuleAndBuildLimitKey(cfg config.ClusterMCPToolRateLimitConfig, toolName string) (*config.LimitRule, string) {
	for _, rule := range cfg.Rules {
		switch rule.By {
		case config.RuleByTool:
			if !rule.MatchesTool(toolName) {
				continue
			}
			return &rule, fmt.Sprintf(ClusterToolRateLimitFormat, cfg.RuleName, rule.TimeWindow, toolName)
		case config.RuleByHeader:
			headerValue, ok := getRequestHeaderValue(rule.Header)
			if !ok {
				continue
			}
			return &rule, fmt.Sprintf(ClusterHeaderRateLimitFormat, cfg.RuleName, rule.Header, rule.TimeWindow, headerValue)
		case config.RuleByHeaderAndTool:
			if !rule.MatchesTool(toolName) {
				continue
			}
			headerValue, ok := getRequestHeaderValue(rule.Header)
			if !ok {
				continue
			}
			return &rule, fmt.Sprintf(ClusterHeaderToolRateLimitFormat, cfg.RuleName, rule.Header, rule.TimeWindow, headerValue, toolName)
		}
	}

	return nil, ""
}

func getRequestHeaderValue(headerName string) (string, bool) {
	headerValue, err := proxywasm.GetHttpRequestHeader(headerName)
	if err != nil {
		log.Debugf("cluster-mcp-tool-rate-limit: failed to get request header %s: %v", headerName, err)
		return "", false
	}
	if headerValue == "" {
		log.Debugf("cluster-mcp-tool-rate-limit: request header %s is empty", headerName)
		return "", false
	}

	return headerValue, true
}

func rejected(cfg config.ClusterMCPToolRateLimitConfig, context LimitContext) {
	headers := map[string][]string{
		RateLimitResetHeader: {strconv.Itoa(context.reset)},
	}
	if cfg.ShowLimitQuotaHeader {
		headers[RateLimitLimitHeader] = []string{strconv.Itoa(context.count)}
		headers[RateLimitRemainingHeader] = []string{"0"}
	}
	_ = proxywasm.SendHttpResponseWithDetail(
		cfg.RejectedCode,
		"cluster-mcp-tool-rate-limit.rejected",
		util.ReconvertHeaders(headers),
		[]byte(cfg.RejectedMsg),
		-1,
	)
}
