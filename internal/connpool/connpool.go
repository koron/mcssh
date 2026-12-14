// Package connpool provides SSH connection pool
package connpool

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/koron/mcssh/internal/config"
	"github.com/koron/mcssh/internal/sshconn"
)

type Pool struct {
	mu    sync.RWMutex
	conns map[string]*conn

	hosts       map[string]config.Host
	defaultHost string
}

type conn struct {
	conn    *sshconn.Conn
	lastUse time.Time
}

func New(hosts map[string]config.Host, defaultHost string) *Pool {
	return &Pool{
		conns:       make(map[string]*conn),
		hosts:       hosts,
		defaultHost: defaultHost,
	}
}

func (p *Pool) Close() error {
	p.mu.Lock()
	for _, conn := range p.conns {
		conn.conn.Close()
	}
	clear(p.conns)
	p.mu.Unlock()
	return nil
}

func (p *Pool) Get(ctx context.Context, hostname string) (*sshconn.Conn, error) {
	p.mu.RLock()
	if conn, ok := p.conns[hostname]; ok {
		conn.lastUse = time.Now()
		p.mu.RUnlock()
		return conn.conn, nil
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	// Re-verification before acquiring a write lock
	if conn, ok := p.conns[hostname]; ok {
		conn.lastUse = time.Now()
		return conn.conn, nil
	}

	host, ok := p.hosts[hostname]
	if !ok {
		return nil, fmt.Errorf("unknown host. available hosts can be checked using the list_hosts tool: %s", hostname)
	}

	connstr := fmt.Sprintf("%s@%s", host.User, host.Addr)
	c, err := sshconn.Connect(connstr, host.Key)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %q: %w", connstr, err)
	}
	p.conns[hostname] = &conn{
		conn:    c,
		lastUse: time.Now(),
	}
	return c, nil
}
