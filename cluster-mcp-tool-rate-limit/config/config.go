package config

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/gjson"
)

type RuleKind string
type ToolMatcherType string

const (
	RuleByTool          RuleKind = "tool"
	RuleByHeader        RuleKind = "header"
	RuleByHeaderAndTool RuleKind = "header_and_tool"

	ExactToolMatcherType  ToolMatcherType = "exact"
	RegexpToolMatcherType ToolMatcherType = "regexp"
	AllToolMatcherType    ToolMatcherType = "all"

	DefaultRejectedCode uint32 = 429
	DefaultRejectedMsg         = "Too many requests"

	Second           int64 = 1
	SecondsPerMinute       = 60 * Second
	SecondsPerHour         = 60 * SecondsPerMinute
	SecondsPerDay          = 24 * SecondsPerHour

	RateLimitLimitHeader     = "X-RateLimit-Limit"
	RateLimitRemainingHeader = "X-RateLimit-Remaining"
	RateLimitResetHeader     = "X-RateLimit-Reset"
)

var timeWindows = map[string]int64{
	"query_per_second": Second,
	"query_per_minute": SecondsPerMinute,
	"query_per_hour":   SecondsPerHour,
	"query_per_day":    SecondsPerDay,
}

type ClusterMCPToolRateLimitConfig struct {
	RuleName             string
	MatchPath            string
	Rules                []LimitRule
	ShowLimitQuotaHeader bool
	RejectedCode         uint32
	RejectedMsg          string
	RedisClient          wrapper.RedisClient
}

type LimitRule struct {
	By          RuleKind
	Header      string
	Tool        string
	ToolMatcher ToolMatcherType
	// ToolRegexp is a compiled regex for tool matching.
	// Note: regexp.Regexp is safe for concurrent use by multiple goroutines.
	ToolRegexp *regexp.Regexp
	Count      int64
	TimeWindow int64
}

func InitRedisClusterClient(json gjson.Result, cfg *ClusterMCPToolRateLimitConfig) error {
	redisConfig := json.Get("redis")
	if !redisConfig.Exists() {
		return errors.New("missing redis in config")
	}

	serviceName := redisConfig.Get("service_name").String()
	if serviceName == "" {
		return errors.New("redis service name must not be empty")
	}

	servicePort := int(redisConfig.Get("service_port").Int())
	if servicePort == 0 {
		if strings.HasSuffix(serviceName, ".static") {
			servicePort = 80
		} else {
			servicePort = 6379
		}
	}

	username := redisConfig.Get("username").String()
	password := redisConfig.Get("password").String()
	timeout := int(redisConfig.Get("timeout").Int())
	if timeout == 0 {
		timeout = 1000
	}

	cfg.RedisClient = wrapper.NewRedisClusterClient(wrapper.FQDNCluster{
		FQDN: serviceName,
		Port: int64(servicePort),
	})
	database := int(redisConfig.Get("database").Int())
	return cfg.RedisClient.Init(username, password, int64(timeout), wrapper.WithDataBase(database))
}

func ParseClusterMCPToolRateLimitConfig(json gjson.Result, cfg *ClusterMCPToolRateLimitConfig) error {
	ruleName := json.Get("rule_name").String()
	if ruleName == "" {
		return errors.New("missing rule_name in config")
	}
	cfg.RuleName = ruleName
	cfg.MatchPath = json.Get("match_path").String()

	rules, err := parseRules(json.Get("rules"))
	if err != nil {
		return err
	}
	cfg.Rules = rules

	if showLimitQuotaHeader := json.Get("show_limit_quota_header"); showLimitQuotaHeader.Exists() {
		cfg.ShowLimitQuotaHeader = showLimitQuotaHeader.Bool()
	}

	if rejectedCode := json.Get("rejected_code"); rejectedCode.Exists() {
		cfg.RejectedCode = uint32(rejectedCode.Uint())
	} else {
		cfg.RejectedCode = DefaultRejectedCode
	}

	if rejectedMsg := json.Get("rejected_msg"); rejectedMsg.Exists() {
		cfg.RejectedMsg = rejectedMsg.String()
	} else {
		cfg.RejectedMsg = DefaultRejectedMsg
	}

	return nil
}

func (r LimitRule) MatchesTool(toolName string) bool {
	switch r.ToolMatcher {
	case AllToolMatcherType:
		return true
	case RegexpToolMatcherType:
		return r.ToolRegexp != nil && r.ToolRegexp.MatchString(toolName)
	default:
		return r.Tool == toolName
	}
}

func parseRules(rulesResult gjson.Result) ([]LimitRule, error) {
	if !rulesResult.Exists() {
		return nil, errors.New("missing rules in config")
	}
	items := rulesResult.Array()
	if len(items) == 0 {
		return nil, errors.New("config rules cannot be empty")
	}

	rules := make([]LimitRule, 0, len(items))
	for _, item := range items {
		rule, err := parseRule(item)
		if err != nil {
			return nil, err
		}
		rules = append(rules, *rule)
	}

	return rules, nil
}

func parseRule(item gjson.Result) (*LimitRule, error) {
	by := RuleKind(strings.TrimSpace(item.Get("by").String()))
	rule := &LimitRule{By: by}

	switch by {
	case RuleByTool:
		if err := initToolMatcher(rule, item.Get("tool").String(), false); err != nil {
			return nil, err
		}
	case RuleByHeader:
		rule.Header = strings.TrimSpace(item.Get("header").String())
		if rule.Header == "" {
			return nil, errors.New("rules by=header requires non-empty header")
		}
	case RuleByHeaderAndTool:
		rule.Header = strings.TrimSpace(item.Get("header").String())
		if rule.Header == "" {
			return nil, errors.New("rules by=header_and_tool requires non-empty header")
		}
		if err := initToolMatcher(rule, item.Get("tool").String(), true); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported rules by value: %s", by)
	}

	configured := false
	for timeWindowKey, duration := range timeWindows {
		q := item.Get(timeWindowKey)
		if !q.Exists() {
			continue
		}
		count := q.Int()
		if count <= 0 {
			return nil, fmt.Errorf("'%s' must be a positive integer, got %d", timeWindowKey, count)
		}
		rule.Count = count
		rule.TimeWindow = duration
		configured = true
		break
	}
	if !configured {
		return nil, errors.New("one of 'query_per_second', 'query_per_minute', 'query_per_hour', or 'query_per_day' must be set for each rule")
	}

	return rule, nil
}

func initToolMatcher(rule *LimitRule, tool string, allowWildcardDefault bool) error {
	tool = strings.TrimSpace(tool)
	if tool == "" {
		if allowWildcardDefault {
			rule.Tool = "*"
			rule.ToolMatcher = AllToolMatcherType
			return nil
		}
		return errors.New("rules by=tool requires non-empty tool")
	}

	rule.Tool = tool
	switch {
	case tool == "*":
		rule.ToolMatcher = AllToolMatcherType
	case strings.HasPrefix(tool, "regexp:"):
		expr := strings.TrimPrefix(tool, "regexp:")
		re, err := regexp.Compile(expr)
		if err != nil {
			return fmt.Errorf("failed to compile regex for tool '%s': %w", tool, err)
		}
		rule.ToolMatcher = RegexpToolMatcherType
		rule.ToolRegexp = re
	default:
		rule.ToolMatcher = ExactToolMatcherType
	}

	return nil
}
