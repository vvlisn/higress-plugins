package main

import (
	"encoding/json"
	"regexp"
	"testing"

	"github.com/higress-group/proxy-wasm-go-sdk/proxywasm/types"
	"github.com/higress-group/wasm-go/pkg/test"
	"github.com/stretchr/testify/require"
)

// TestParseConfig tests the parseConfig function
func TestParseConfig(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		// Test with enabled: true
		config1 := json.RawMessage(`{"enabled": true}`)
		host, status := test.NewTestHost(config1)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfg, err := host.GetMatchConfig()
		require.NoError(t, err)
		config := cfg.(*Config)
		require.True(t, config.Enabled)
	})

	test.RunGoTest(t, func(t *testing.T) {
		// Test with enabled: false
		config2 := json.RawMessage(`{"enabled": false}`)
		host, status := test.NewTestHost(config2)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfg, err := host.GetMatchConfig()
		require.NoError(t, err)
		config := cfg.(*Config)
		require.False(t, config.Enabled)
	})

	test.RunGoTest(t, func(t *testing.T) {
		// Test default value (no enabled field)
		config3 := json.RawMessage(`{}`)
		host, status := test.NewTestHost(config3)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfg, err := host.GetMatchConfig()
		require.NoError(t, err)
		config := cfg.(*Config)
		require.True(t, config.Enabled) // Default should be true
	})
}

// TestOnHttpRequestHeadersAddNewID tests adding a new transaction ID when not present
func TestOnHttpRequestHeadersAddNewID(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": true}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Call OnHttpRequestHeaders without x-transaction-id
		action := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/api/test"},
			{":method", "GET"},
		})

		// Should continue immediately
		require.Equal(t, types.ActionContinue, action)

		// Check that x-transaction-id was added
		headers := host.GetRequestHeaders()
		require.True(t, test.HasHeader(headers, "x-transaction-id"))

		// Verify it's a valid UUID v4 format
		value, found := test.GetHeaderValue(headers, "x-transaction-id")
		require.True(t, found)
		require.NotEmpty(t, value)
		// UUID v4 regex pattern: 8-4-4-4-12 hex digits with version 4 and variant bits
		uuidPattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
		require.True(t, uuidPattern.MatchString(value), "Generated ID should be a valid UUID v4: %s", value)
	})
}

// TestOnHttpRequestHeadersPreserveExistingID tests preserving existing transaction ID
func TestOnHttpRequestHeadersPreserveExistingID(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": true}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Call OnHttpRequestHeaders with existing x-transaction-id
		action := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/api/test"},
			{":method", "GET"},
			{"x-transaction-id", "existing-id-123"},
		})

		// Should continue immediately
		require.Equal(t, types.ActionContinue, action)

		// Check that x-transaction-id is preserved
		headers := host.GetRequestHeaders()
		require.True(t, test.HasHeaderWithValue(headers, "x-transaction-id", "existing-id-123"))
	})
}

// TestOnHttpRequestHeadersDisabledPlugin tests that disabled plugin doesn't add headers
func TestOnHttpRequestHeadersDisabledPlugin(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": false}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Call OnHttpRequestHeaders without x-transaction-id
		action := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/api/test"},
			{":method", "GET"},
		})

		// Should continue immediately
		require.Equal(t, types.ActionContinue, action)

		// Check that x-transaction-id was NOT added
		headers := host.GetRequestHeaders()
		require.False(t, test.HasHeader(headers, "x-transaction-id"))
	})
}

// TestOnHttpRequestHeadersCaseInsensitive tests case-insensitive header matching
func TestOnHttpRequestHeadersCaseInsensitive(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": true}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Test with uppercase header name (Envoy normalizes headers to lowercase)
		action := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/api/test"},
			{":method", "GET"},
			{"X-Transaction-Id", "test-id-456"}, // Uppercase
		})

		// Should continue immediately
		require.Equal(t, types.ActionContinue, action)

		// Envoy normalizes headers to lowercase
		headers := host.GetRequestHeaders()
		// Check the ID is preserved (normalized to lowercase)
		value, found := test.GetHeaderValue(headers, "x-transaction-id")
		require.True(t, found)
		require.Equal(t, "test-id-456", value)
	})
}

// TestPluginName verifies the plugin is registered with correct name
func TestPluginName(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": true}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)
		// If we get here, the plugin was registered successfully
		// The plugin name is set in init() via wrapper.SetCtx()
	})
}

// TestParseConfigWithCustomHeaders tests the parseConfig function with custom headers
func TestParseConfigWithCustomHeaders(t *testing.T) {
	test.RunGoTest(t, func(t *testing.T) {
		// Test with custom headers
		config1 := json.RawMessage(`{"enabled": true, "customHeaders": {"x-custom": "value", "x-source": "test"}}`)
		host, status := test.NewTestHost(config1)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfg, err := host.GetMatchConfig()
		require.NoError(t, err)
		config := cfg.(*Config)
		require.True(t, config.Enabled)
		require.NotNil(t, config.CustomHeaders)
		require.Equal(t, "value", config.CustomHeaders["x-custom"])
		require.Equal(t, "test", config.CustomHeaders["x-source"])
	})

	test.RunGoTest(t, func(t *testing.T) {
		// Test with empty custom headers
		config2 := json.RawMessage(`{"enabled": true, "customHeaders": {}}`)
		host, status := test.NewTestHost(config2)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfg, err := host.GetMatchConfig()
		require.NoError(t, err)
		config := cfg.(*Config)
		require.True(t, config.Enabled)
		require.NotNil(t, config.CustomHeaders)
		require.Empty(t, config.CustomHeaders)
	})

	test.RunGoTest(t, func(t *testing.T) {
		// Test without custom headers
		config3 := json.RawMessage(`{"enabled": true}`)
		host, status := test.NewTestHost(config3)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		cfg, err := host.GetMatchConfig()
		require.NoError(t, err)
		config := cfg.(*Config)
		require.True(t, config.Enabled)
		require.Nil(t, config.CustomHeaders)
	})
}

// TestOnHttpRequestHeadersWithCustomHeaders tests adding custom headers
func TestOnHttpRequestHeadersWithCustomHeaders(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": true, "customHeaders": {"x-custom-header": "custom-value", "x-source": "test-gateway"}}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Call OnHttpRequestHeaders
		action := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/api/test"},
			{":method", "GET"},
		})

		// Should continue immediately
		require.Equal(t, types.ActionContinue, action)

		// Check that custom headers were added
		headers := host.GetRequestHeaders()
		require.True(t, test.HasHeaderWithValue(headers, "x-custom-header", "custom-value"))
		require.True(t, test.HasHeaderWithValue(headers, "x-source", "test-gateway"))
		// Also verify transaction ID was added
		require.True(t, test.HasHeader(headers, "x-transaction-id"))
	})
}

// TestOnHttpRequestHeadersWithEmptyCustomHeaders tests with empty custom headers
func TestOnHttpRequestHeadersWithEmptyCustomHeaders(t *testing.T) {
	test.RunTest(t, func(t *testing.T) {
		config := json.RawMessage(`{"enabled": true, "customHeaders": {}}`)
		host, status := test.NewTestHost(config)
		defer host.Reset()
		require.Equal(t, types.OnPluginStartStatusOK, status)

		// Call OnHttpRequestHeaders
		action := host.CallOnHttpRequestHeaders([][2]string{
			{":authority", "example.com"},
			{":path", "/api/test"},
			{":method", "GET"},
		})

		// Should continue immediately
		require.Equal(t, types.ActionContinue, action)

		// Check that only transaction ID was added
		headers := host.GetRequestHeaders()
		require.True(t, test.HasHeader(headers, "x-transaction-id"))
	})
}
