package util

import (
	"sort"
	"strings"
)

// PathWithoutQuery strips the query string so prefix matching is stable.
func PathWithoutQuery(path string) string {
	if idx := strings.IndexByte(path, '?'); idx >= 0 {
		return path[:idx]
	}
	return path
}

// IsJSONArray reports whether the request body starts with a JSON array.
func IsJSONArray(body []byte) bool {
	trimmed := strings.TrimSpace(string(body))
	return len(trimmed) > 0 && trimmed[0] == '['
}

// ReconvertHeaders converts map headers to envoy style pairs.
func ReconvertHeaders(hs map[string][]string) [][2]string {
	var ret [][2]string
	for k, vs := range hs {
		for _, v := range vs {
			ret = append(ret, [2]string{k, v})
		}
	}
	sort.SliceStable(ret, func(i, j int) bool {
		return ret[i][0] < ret[j][0]
	})
	return ret
}
