package config

import (
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/tidwall/gjson"
)

func mustCompileRegexp(pattern string) *regexp.Regexp {
	re, _ := regexp.Compile(pattern)
	return re
}

func TestMatchesTool(t *testing.T) {
	tests := []struct {
		name     string
		rule     LimitRule
		toolName string
		expected bool
	}{
		{
			name: "all matcher - matches any tool",
			rule: LimitRule{
				ToolMatcher: AllToolMatcherType,
			},
			toolName: "any_tool_name",
			expected: true,
		},
		{
			name: "exact matcher - matches",
			rule: LimitRule{
				ToolMatcher: ExactToolMatcherType,
				Tool:        "get_weather",
			},
			toolName: "get_weather",
			expected: true,
		},
		{
			name: "exact matcher - not matches",
			rule: LimitRule{
				ToolMatcher: ExactToolMatcherType,
				Tool:        "get_weather",
			},
			toolName: "search_docs",
			expected: false,
		},
		{
			name: "regexp matcher - matches",
			rule: LimitRule{
				ToolMatcher: RegexpToolMatcherType,
				ToolRegexp:  mustCompileRegexp("^search_.*"),
			},
			toolName: "search_docs",
			expected: true,
		},
		{
			name: "regexp matcher - not matches",
			rule: LimitRule{
				ToolMatcher: RegexpToolMatcherType,
				ToolRegexp:  mustCompileRegexp("^search_.*"),
			},
			toolName: "get_weather",
			expected: false,
		},
		{
			name: "regexp matcher - nil regexp",
			rule: LimitRule{
				ToolMatcher: RegexpToolMatcherType,
				ToolRegexp:  nil,
			},
			toolName: "any_tool",
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := tt.rule.MatchesTool(tt.toolName)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestParseClusterMCPToolRateLimitConfig(t *testing.T) {
	tests := []struct {
		name        string
		json        string
		expectError bool
		validate    func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig)
	}{
		{
			name: "valid config with all fields",
			json: `{
				"rule_name": "test-rule",
				"match_path": "/mcp-server",
				"show_limit_quota_header": true,
				"rejected_code": 503,
				"rejected_msg": "Custom error message",
				"rules": [
					{
						"by": "tool",
						"tool": "get_weather",
						"query_per_second": 10
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Equal(t, "test-rule", cfg.RuleName)
				assert.Equal(t, "/mcp-server", cfg.MatchPath)
				assert.True(t, cfg.ShowLimitQuotaHeader)
				assert.Equal(t, uint32(503), cfg.RejectedCode)
				assert.Equal(t, "Custom error message", cfg.RejectedMsg)
				assert.Len(t, cfg.Rules, 1)
			},
		},
		{
			name: "missing rule_name",
			json: `{
				"rules": [
					{
						"by": "tool",
						"tool": "get_weather",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "missing rules",
			json: `{
				"rule_name": "test-rule"
			}`,
			expectError: true,
		},
		{
			name: "empty rules array",
			json: `{
				"rule_name": "test-rule",
				"rules": []
			}`,
			expectError: true,
		},
		{
			name: "default values",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "get_weather",
						"query_per_second": 10
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Equal(t, uint32(DefaultRejectedCode), cfg.RejectedCode)
				assert.Equal(t, DefaultRejectedMsg, cfg.RejectedMsg)
				assert.False(t, cfg.ShowLimitQuotaHeader)
				assert.Equal(t, "", cfg.MatchPath)
			},
		},
		{
			name: "rule by header",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "header",
						"header": "x-user-id",
						"query_per_minute": 60
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Len(t, cfg.Rules, 1)
				assert.Equal(t, RuleByHeader, cfg.Rules[0].By)
				assert.Equal(t, "x-user-id", cfg.Rules[0].Header)
				assert.Equal(t, int64(60), cfg.Rules[0].Count)
				assert.Equal(t, SecondsPerMinute, cfg.Rules[0].TimeWindow)
			},
		},
		{
			name: "rule by header and tool",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "header_and_tool",
						"header": "x-user-id",
						"tool": "get_weather",
						"query_per_hour": 100
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Len(t, cfg.Rules, 1)
				assert.Equal(t, RuleByHeaderAndTool, cfg.Rules[0].By)
				assert.Equal(t, "x-user-id", cfg.Rules[0].Header)
				assert.Equal(t, "get_weather", cfg.Rules[0].Tool)
				assert.Equal(t, int64(100), cfg.Rules[0].Count)
				assert.Equal(t, SecondsPerHour, cfg.Rules[0].TimeWindow)
			},
		},
		{
			name: "rule with regexp tool",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "regexp:^search_.*",
						"query_per_day": 1000
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Len(t, cfg.Rules, 1)
				assert.Equal(t, RegexpToolMatcherType, cfg.Rules[0].ToolMatcher)
				assert.NotNil(t, cfg.Rules[0].ToolRegexp)
				assert.Equal(t, int64(1000), cfg.Rules[0].Count)
				assert.Equal(t, SecondsPerDay, cfg.Rules[0].TimeWindow)
			},
		},
		{
			name: "rule with wildcard tool",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "*",
						"query_per_second": 100
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Len(t, cfg.Rules, 1)
				assert.Equal(t, AllToolMatcherType, cfg.Rules[0].ToolMatcher)
			},
		},
		{
			name: "rule with default tool for header_and_tool",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "header_and_tool",
						"header": "x-user-id",
						"query_per_second": 10
					}
				]
			}`,
			expectError: false,
			validate: func(t *testing.T, cfg *ClusterMCPToolRateLimitConfig) {
				assert.Len(t, cfg.Rules, 1)
				assert.Equal(t, "*", cfg.Rules[0].Tool)
				assert.Equal(t, AllToolMatcherType, cfg.Rules[0].ToolMatcher)
			},
		},
		{
			name: "invalid by value",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "invalid_type",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "missing header for header rule",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "header",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "missing header for header_and_tool rule",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "header_and_tool",
						"tool": "get_weather",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "missing tool for tool rule",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "invalid count value",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "get_weather",
						"query_per_second": 0
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "negative count value",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "get_weather",
						"query_per_second": -1
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "missing time window",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "get_weather"
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "invalid regexp",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "tool",
						"tool": "regexp:[invalid",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
		{
			name: "invalid regexp in header_and_tool rule",
			json: `{
				"rule_name": "test-rule",
				"rules": [
					{
						"by": "header_and_tool",
						"header": "x-user-id",
						"tool": "regexp:[invalid",
						"query_per_second": 10
					}
				]
			}`,
			expectError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			json := gjson.Parse(tt.json)
			cfg := &ClusterMCPToolRateLimitConfig{}
			err := ParseClusterMCPToolRateLimitConfig(json, cfg)

			if tt.expectError {
				assert.Error(t, err)
			} else {
				assert.NoError(t, err)
				if tt.validate != nil {
					tt.validate(t, cfg)
				}
			}
		})
	}
}

func TestConstants(t *testing.T) {
	t.Run("time windows", func(t *testing.T) {
		assert.Equal(t, int64(1), Second)
		assert.Equal(t, int64(60), SecondsPerMinute)
		assert.Equal(t, int64(3600), SecondsPerHour)
		assert.Equal(t, int64(86400), SecondsPerDay)
	})

	t.Run("rule kinds", func(t *testing.T) {
		assert.Equal(t, RuleKind("tool"), RuleByTool)
		assert.Equal(t, RuleKind("header"), RuleByHeader)
		assert.Equal(t, RuleKind("header_and_tool"), RuleByHeaderAndTool)
	})

	t.Run("tool matcher types", func(t *testing.T) {
		assert.Equal(t, ToolMatcherType("exact"), ExactToolMatcherType)
		assert.Equal(t, ToolMatcherType("regexp"), RegexpToolMatcherType)
		assert.Equal(t, ToolMatcherType("all"), AllToolMatcherType)
	})

	t.Run("rate limit headers", func(t *testing.T) {
		assert.Equal(t, "X-RateLimit-Limit", RateLimitLimitHeader)
		assert.Equal(t, "X-RateLimit-Remaining", RateLimitRemainingHeader)
		assert.Equal(t, "X-RateLimit-Reset", RateLimitResetHeader)
	})

	t.Run("defaults", func(t *testing.T) {
		assert.Equal(t, uint32(429), DefaultRejectedCode)
		assert.Equal(t, "Too many requests", DefaultRejectedMsg)
	})
}

// Benchmark tests

func BenchmarkMatchesTool_Exact(b *testing.B) {
	rule := LimitRule{
		ToolMatcher: ExactToolMatcherType,
		Tool:        "get_weather",
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rule.MatchesTool("get_weather")
	}
}

func BenchmarkMatchesTool_All(b *testing.B) {
	rule := LimitRule{
		ToolMatcher: AllToolMatcherType,
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rule.MatchesTool("any_tool_name")
	}
}

func BenchmarkMatchesTool_Regexp(b *testing.B) {
	rule := LimitRule{
		ToolMatcher: RegexpToolMatcherType,
		ToolRegexp:  mustCompileRegexp("^search_.*"),
	}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rule.MatchesTool("search_documents")
	}
}

func BenchmarkParseClusterMCPToolRateLimitConfig(b *testing.B) {
	json := `{
		"rule_name": "mcp-tool-limit",
		"match_path": "/mcp-server",
		"show_limit_quota_header": true,
		"rejected_code": 429,
		"rejected_msg": "Too many requests",
		"rules": [
			{
				"by": "header_and_tool",
				"header": "x-obot-user",
				"tool": "get_weather",
				"query_per_second": 5
			},
			{
				"by": "tool",
				"tool": "search_docs",
				"query_per_minute": 100
			},
			{
				"by": "header",
				"header": "x-obot-user",
				"query_per_minute": 20
			}
		]
	}`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parsed := gjson.Parse(json)
		cfg := &ClusterMCPToolRateLimitConfig{}
		ParseClusterMCPToolRateLimitConfig(parsed, cfg)
	}
}

func BenchmarkParseRule_ByTool(b *testing.B) {
	json := `{
		"by": "tool",
		"tool": "get_weather",
		"query_per_second": 10
	}`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parsed := gjson.Parse(json)
		parseRule(parsed)
	}
}

func BenchmarkParseRule_ByHeader(b *testing.B) {
	json := `{
		"by": "header",
		"header": "x-user-id",
		"query_per_minute": 60
	}`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parsed := gjson.Parse(json)
		parseRule(parsed)
	}
}

func BenchmarkParseRule_ByHeaderAndTool(b *testing.B) {
	json := `{
		"by": "header_and_tool",
		"header": "x-obot-user",
		"tool": "get_weather",
		"query_per_hour": 100
	}`

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		parsed := gjson.Parse(json)
		parseRule(parsed)
	}
}
