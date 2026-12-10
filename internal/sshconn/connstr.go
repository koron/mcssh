package sshconn

import (
	"fmt"
	"net"
	"strings"
)

const defaultSSHPort = "22"

// parseConnstr parses a "[user@]host[:port]" connection string into a non-empty user
// and a dialable "host:port" address, returning an error if user is omitted.
func parseConnstr(connstr string) (user, addr string, err error) {
	s := strings.TrimSpace(connstr)
	if s == "" {
		return "", "", fmt.Errorf("empty connection string")
	}

	// Require an explicit user before "@" for MCP tool invocations.
	at := strings.LastIndexByte(s, '@')
	if at < 0 {
		return "", "", fmt.Errorf("missing user in %q (expected user@host[:port])", connstr)
	}

	user = s[:at]
	s = s[at+1:]
	if user == "" {
		return "", "", fmt.Errorf("empty user in %q", connstr)
	}
	if strings.ContainsAny(user, "/\\") {
		return "", "", fmt.Errorf("invalid character in user %q", user)
	}

	if s == "" {
		return "", "", fmt.Errorf("missing host in %q", connstr)
	}

	host, port, err := splitHostPortFlexible(s)
	if err != nil {
		return "", "", fmt.Errorf("invalid host/port in %q: %w", connstr, err)
	}
	if host == "" {
		return "", "", fmt.Errorf("empty host in %q", connstr)
	}
	if port == "" {
		port = defaultSSHPort
	}

	return user, net.JoinHostPort(host, port), nil
}

func splitHostPortFlexible(hostport string) (host, port string, err error) {
	// Handle bracketed hosts such as IPv6 literals or "[host]:port".
	if strings.HasPrefix(hostport, "[") {
		h, p, err := net.SplitHostPort(hostport)
		if err == nil {
			return h, p, nil
		}
		// Allow bracketed IPv6 literals without an explicit port, such as "[::1]".
		if strings.HasSuffix(hostport, "]") && len(hostport) > 2 {
			inner := hostport[1 : len(hostport)-1]
			if ip := net.ParseIP(inner); ip != nil && ip.To4() == nil {
				return inner, "", nil
			}
		}
		return "", "", err
	}

	// Distinguish between "host:port" and an unbracketed IPv6 literal.
	if strings.ContainsRune(hostport, ':') {
		if h, p, err := net.SplitHostPort(hostport); err == nil {
			return h, p, nil
		}
		// Allow bare IPv6 literals without a port, such as "fd00::1".
		if ip := net.ParseIP(hostport); ip != nil && ip.To4() == nil {
			return hostport, "", nil
		}
		return "", "", fmt.Errorf("missing port or invalid address %q", hostport)
	}

	return hostport, "", nil
}
