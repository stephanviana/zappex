package mcp

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
)

type agentPresence struct {
	api     *AgentClient
	once    sync.Once
	cancel  context.CancelFunc
	done    chan struct{}
	id      string
	name    string
	version string
}

func (p *agentPresence) start(ctx context.Context, name, version string) {
	p.once.Do(func() {
		if len(name) > 120 {
			name = name[:120]
		}
		if len(version) > 80 {
			version = version[:80]
		}
		p.id = uuid.NewString()
		p.name = name
		p.version = version
		p.done = make(chan struct{})
		live, cancel := context.WithCancel(context.WithoutCancel(ctx))
		p.cancel = cancel
		go func() {
			defer close(p.done)
			ticker := time.NewTicker(20 * time.Second)
			defer ticker.Stop()
			for {
				p.report(live, false)
				select {
				case <-live.Done():
					return
				case <-ticker.C:
				}
			}
		}()
	})
}
func (p *agentPresence) report(ctx context.Context, closed bool) {
	bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_ = p.api.PostJSON(bounded, "/manage/mcp/presence", map[string]any{"id": p.id, "name": p.name, "version": p.version, "closed": closed}, nil)
}
func (p *agentPresence) close() {
	if p.cancel == nil {
		return
	}
	p.cancel()
	<-p.done
	p.report(context.Background(), true)
}
