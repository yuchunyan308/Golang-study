package router

import (
	"sort"
	"strings"
	"sync/atomic"

	"light-gateway/config"
)

type Table struct {
	routes atomic.Value // []config.RouteConfig
}

func NewTable(initial []config.RouteConfig) *Table {
	t := &Table{}
	t.Update(initial)
	return t
}

func (t *Table) Update(routes []config.RouteConfig) {
	sorted := make([]config.RouteConfig, len(routes))
	copy(sorted, routes)
	// 最长前缀优先匹配
	sort.Slice(sorted, func(i, j int) bool {
		return len(sorted[i].Path) > len(sorted[j].Path)
	})
	t.routes.Store(sorted)
}

func (t *Table) Match(reqPath string) (config.RouteConfig, bool) {
	val := t.routes.Load()
	if val == nil {
		return config.RouteConfig{}, false
	}
	list := val.([]config.RouteConfig)
	for _, r := range list {
		if reqPath == r.Path || strings.HasPrefix(reqPath, r.Path+"/") || r.Path == "/" {
			return r, true
		}
	}
	return config.RouteConfig{}, false
}
