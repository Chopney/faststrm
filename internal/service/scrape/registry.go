package scrape

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/wabisabi926/faststrm/internal/model"
)

var providerIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]*$`)

// Registry Provider 工厂注册表。
//
// 内置 Provider 在进程启动时注册；后续外部 sidecar/声明式来源也走同一注册表，
// UI 通过 Descriptors() 渲染来源列表。
type Registry struct {
	mu        sync.RWMutex
	factories map[string]Factory
}

// NewRegistry 创建空注册表。
func NewRegistry() *Registry {
	return &Registry{factories: make(map[string]Factory)}
}

// Register 注册一个来源工厂。
func (r *Registry) Register(f Factory) error {
	id := strings.TrimSpace(f.Descriptor.ID)
	if !providerIDRe.MatchString(id) {
		return fmt.Errorf("invalid provider id %q", id)
	}
	if f.New == nil {
		return fmt.Errorf("provider %q: nil factory", id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.factories[id]; exists {
		return fmt.Errorf("provider %q already registered", id)
	}
	f.Descriptor.ID = id
	r.factories[id] = f
	return nil
}

// Build 按当前配置创建 Provider。
func (r *Registry) Build(id string, cfg model.ScrapeProviderConfig) (Provider, bool) {
	r.mu.RLock()
	f, ok := r.factories[id]
	r.mu.RUnlock()
	if !ok {
		return nil, false
	}
	return f.New(cfg), true
}

// Descriptor 返回单个来源描述。
func (r *Registry) Descriptor(id string) (Descriptor, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	f, ok := r.factories[id]
	return f.Descriptor, ok
}

// Descriptors 返回按 ID 排序的来源描述。
func (r *Registry) Descriptors() []Descriptor {
	r.mu.RLock()
	out := make([]Descriptor, 0, len(r.factories))
	for _, f := range r.factories {
		out = append(out, f.Descriptor)
	}
	r.mu.RUnlock()
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// IDs 返回已注册来源 ID。
func (r *Registry) IDs() []string {
	descs := r.Descriptors()
	out := make([]string, 0, len(descs))
	for _, d := range descs {
		out = append(out, d.ID)
	}
	return out
}
