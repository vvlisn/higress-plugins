// Package main contains Redis Lua scripts for rate limiting.
// These scripts are executed atomically on the Redis server.
package main

// FixedWindowScript implements a fixed-window rate limiting algorithm.
// It atomically checks and increments a counter for the given key within a time window.
//
// Parameters:
//   - KEYS[1]: The Redis key to track the counter
//   - ARGV[1]: The threshold/limit count
//   - ARGV[2]: The time window in seconds (TTL for the key)
//
// Returns an array of 3 integers: {threshold, current_count, ttl}
const FixedWindowScript = `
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
