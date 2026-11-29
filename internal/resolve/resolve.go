package resolve

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"
)

// queryTimeout bounds one nameserver. A dead server must not spend the time
// that belongs to the next one.
var queryTimeout = 4 * time.Second

func Lookup(ctx context.Context, host string, servers []string) ([]string, error) {
	host = strings.TrimSuffix(strings.TrimSpace(host), ".")
	if net.ParseIP(host) != nil {
		return []string{host}, nil
	}
	if len(servers) == 0 {
		return lookupWithin(ctx, host, nil)
	}
	var last error
	for _, server := range servers {
		if ctx.Err() != nil {
			if last == nil {
				last = ctx.Err()
			}
			break
		}
		ips, err := lookupWithin(ctx, host, &server)
		if err == nil && len(ips) > 0 {
			return ips, nil
		}
		if err != nil {
			last = err
		}
	}
	if last == nil {
		last = fmt.Errorf("没有地址")
	}
	return nil, last
}

func lookupWithin(ctx context.Context, host string, server *string) ([]string, error) {
	cctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	return lookupResolver(cctx, host, server)
}

func lookupResolver(ctx context.Context, host string, server *string) ([]string, error) {
	resolver := net.DefaultResolver
	if server != nil {
		target := ensurePort(*server)
		resolver = &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
				d := net.Dialer{Timeout: 3 * time.Second}
				return d.DialContext(ctx, "udp", target)
			},
		}
	}
	list, err := resolver.LookupIPAddr(ctx, host)
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]struct{}{}
	for _, item := range list {
		ip := item.IP
		if v4 := ip.To4(); v4 != nil {
			ip = v4
		}
		text := ip.String()
		if _, ok := seen[text]; ok {
			continue
		}
		seen[text] = struct{}{}
		out = append(out, text)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有地址")
	}
	return out, nil
}

func ensurePort(server string) string {
	server = strings.TrimSpace(server)
	if _, _, err := net.SplitHostPort(server); err == nil {
		return server
	}
	return net.JoinHostPort(server, "53")
}
