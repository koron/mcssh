// Package connpool provides SSH connection pool
package connpool

import (
	"context"
	"errors"
	"fmt"
	"io"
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
	name    string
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

const (
	pingInterval  = time.Minute
	reconnectWait = 500 * time.Millisecond
)

func (p *Pool) Get(ctx context.Context, hostname string) (*sshconn.Conn, error) {
	conn, err := p.getConn(ctx, hostname)
	if err != nil {
		return nil, err
	}
	if time.Since(conn.lastUse) < pingInterval {
		return conn.conn, nil
	}
	err = conn.conn.Ping(ctx)
	if err == nil {
		conn.lastUse = time.Now()
		return conn.conn, nil
	}
	if !errors.Is(err, io.EOF) {
		return nil, err
	}
	time.Sleep(reconnectWait)
	// Remove current connection, create new one.
	p.mu.Lock()
	defer p.mu.Unlock()
	p.removeConn(conn)
	conn2, err := p.newConn(ctx, hostname)
	if err != nil {
		return nil, err
	}
	return conn2.conn, nil
}

func (p *Pool) getConn(ctx context.Context, hostname string) (*conn, error) {
	p.mu.RLock()
	if conn, ok := p.conns[hostname]; ok {
		p.mu.RUnlock()
		return conn, nil
	}
	p.mu.RUnlock()

	p.mu.Lock()
	defer p.mu.Unlock()
	// Re-verification before acquiring a write lock
	if conn, ok := p.conns[hostname]; ok {
		return conn, nil
	}
	return p.newConn(ctx, hostname)
}

func (p *Pool) newConn(ctx context.Context, hostname string) (*conn, error) {
	host, ok := p.hosts[hostname]
	if !ok {
		return nil, fmt.Errorf("unknown host. available hosts can be checked using the list_hosts tool: %s", hostname)
	}
	connstr := fmt.Sprintf("%s@%s", host.User, host.Addr)
	c, err := sshconn.Connect(connstr, host.Key)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to %q: %w", connstr, err)
	}
	conn := &conn{
		name:    hostname,
		conn:    c,
		lastUse: time.Now(),
	}
	p.conns[hostname] = conn
	return conn, nil
}

func (p *Pool) removeConn(conn *conn) {
	conn.conn.Close()
	delete(p.conns, conn.name)
}

func (p *Pool) Touch(hostname string) {
	if conn, ok := p.conns[hostname]; ok {
		conn.lastUse = time.Now()
	}
}
