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
	mu      sync.Mutex
	connstr string
	keyspec string
	conn    *sshconn.Conn
	lastUse time.Time
	reconnectErr     error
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
	for _, c := range p.conns {
		if c.conn != nil {
			c.conn.Close()
		}
	}
	clear(p.conns)
	p.mu.Unlock()
	return nil
}

const (
	pingInterval  = time.Minute
	reconnectWait = 500 * time.Millisecond
)

func (p *Pool) Get(ctx context.Context, hostname string) (*sshconn.Conn, error) {
	c, err := p.getConn(ctx, hostname)
	if err != nil {
		return nil, err
	}
	if c.conn == nil {
		return nil, fmt.Errorf("reconnection to host %s has been failed: %w", hostname, c.reconnectErr)
	}
	if time.Since(c.lastUse) < pingInterval {
		return c.conn, nil
	}
	err = c.conn.Ping(ctx)
	if err == nil {
		c.touch()
		return c.conn, nil
	}

	// Reconnect the conn
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.connect(ctx); err != nil {
		c.reconnectErr = err
		return nil, err
	}
	return c.conn, nil
}

func (p *Pool) getConn(ctx context.Context, hostname string) (*conn, error) {
	if c, ok := p.get(hostname); ok {
		return c, nil
	}

	// Re-verification after acquired a write lock
	p.mu.Lock()
	defer p.mu.Unlock()
	if c, ok := p.conns[hostname]; ok {
		return c, nil
	}

	host, ok := p.hosts[hostname]
	if !ok {
		return nil, fmt.Errorf("unknown host. available hosts can be checked using the list_hosts tool: %s", hostname)
	}
	c := &conn{
		connstr: fmt.Sprintf("%s@%s", host.User, host.Addr),
		keyspec: host.Key,
	}
	err := c.connect(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %q: %w", c.connstr, err)
	}
	p.conns[hostname] = c
	return c, nil
}

func (p *Pool) get(hostname string) (*conn, bool) {
	p.mu.RLock()
	c, ok := p.conns[hostname]
	p.mu.RUnlock()
	return c, ok
}

func (p *Pool) Touch(hostname string) {
	if c, ok := p.get(hostname); ok {
		c.touch()
	}
}

func (c *conn) touch() {
	c.mu.Lock()
	c.lastUse = time.Now()
	c.mu.Unlock()
}

func (c *conn) connect(ctx context.Context) error {
	if c.conn != nil {
		c.conn.Close()
		c.conn = nil
		time.Sleep(reconnectWait)
	}
	sc, err := sshconn.Connect(c.connstr, c.keyspec)
	if err != nil {
		return fmt.Errorf("failed to connect to %q: %w", c.connstr, err)
	}
	c.conn = sc
	c.lastUse = time.Now()
	return nil
}
