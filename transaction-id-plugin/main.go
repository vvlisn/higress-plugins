package main

import (
	"github.com/google/uuid"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm"
	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/log"
	"github.com/higress-group/wasm-go/pkg/wrapper"
	"github.com/tidwall/gjson"
)

func main() {}

func init() {
	wrapper.SetCtx(
		"transaction-id-plugin",
		wrapper.ParseConfig(parseConfig),
		wrapper.ProcessRequestHeaders(onHttpRequestHeaders),
	)
}

const (
	TransactionIDHeader = "x-transaction-id"
)

// Config 插件配置结构
type Config struct {
	Enabled       bool              `json:"enabled"`
	CustomHeaders map[string]string `json:"customHeaders"`
}

func parseConfig(json gjson.Result, config *Config) error {
	enabled := json.Get("enabled")
	if !enabled.Exists() {
		// 默认启用
		config.Enabled = true
	} else {
		config.Enabled = enabled.Bool()
	}

	// 解析自定义请求头配置
	customHeaders := json.Get("customHeaders")
	if customHeaders.Exists() && customHeaders.IsObject() {
		config.CustomHeaders = make(map[string]string)
		customHeaders.ForEach(func(key, value gjson.Result) bool {
			config.CustomHeaders[key.String()] = value.String()
			return true
		})
	}

	return nil
}

func onHttpRequestHeaders(ctx wrapper.HttpContext, config Config) types.Action {
	// 如果插件被禁用，直接返回
	if !config.Enabled {
		return types.ActionContinue
	}

	// 检查请求中是否已存在 x-transaction-id header
	existingID, err := proxywasm.GetHttpRequestHeader(TransactionIDHeader)
	if err != nil || existingID == "" {
		// Header 不存在，生成 UUID v4
		newID := uuid.New().String()
		if err := proxywasm.AddHttpRequestHeader(TransactionIDHeader, newID); err != nil {
			log.Errorf("Failed to add transaction ID header: %v", err)
		} else {
			log.Infof("Added transaction ID: %s", newID)
		}
	} else {
		log.Debugf("Transaction ID already exists: %s", existingID)
	}

	// 添加自定义请求头
	for key, value := range config.CustomHeaders {
		if err := proxywasm.AddHttpRequestHeader(key, value); err != nil {
			log.Errorf("Failed to add custom header %s: %v", key, err)
		} else {
			log.Infof("Added custom header: %s = %s", key, value)
		}
	}

	return types.ActionContinue
}
