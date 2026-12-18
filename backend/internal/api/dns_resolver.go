package api

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"
)

const dnsLookupTimeout = 3 * time.Second

// dnsClient выполняет DNS-запросы через заданный список серверов с резервированием
type dnsClient struct {
	resolvers []*net.Resolver
}

// newDNSClient создаёт DNS-клиент. Если servers пуст — используется системный резолвер.
func newDNSClient(servers []string) *dnsClient {
	if len(servers) == 0 {
		return &dnsClient{resolvers: []*net.Resolver{net.DefaultResolver}}
	}

	resolvers := make([]*net.Resolver, 0, len(servers))
	for _, raw := range servers {
		addr := normalizeDNSAddr(raw)
		if addr == "" {
			continue
		}
		serverAddr := addr
		resolvers = append(resolvers, &net.Resolver{
			PreferGo: true,
			Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
				d := &net.Dialer{Timeout: dnsLookupTimeout}
				return d.DialContext(ctx, network, serverAddr)
			},
		})
	}

	if len(resolvers) == 0 {
		return &dnsClient{resolvers: []*net.Resolver{net.DefaultResolver}}
	}
	return &dnsClient{resolvers: resolvers}
}

// normalizeDNSAddr добавляет порт :53, если порт не указан
func normalizeDNSAddr(raw string) string {
	addr := strings.TrimSpace(raw)
	if addr == "" {
		return ""
	}
	if _, _, err := net.SplitHostPort(addr); err == nil {
		return addr
	}
	return net.JoinHostPort(addr, "53")
}

// isDNSNotFound проверяет, что DNS-сервер штатно ответил отсутствием записи
func isDNSNotFound(err error) bool {
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return dnsErr.IsNotFound
	}
	return false
}

// LookupMX запрашивает MX-записи домена
func (d *dnsClient) LookupMX(domain string) ([]*net.MX, error) {
	var lastErr error
	for _, r := range d.resolvers {
		ctx, cancel := context.WithTimeout(context.Background(), dnsLookupTimeout)
		mxs, err := r.LookupMX(ctx, domain)
		cancel()
		if err == nil || isDNSNotFound(err) {
			return mxs, err
		}
		lastErr = err
	}
	return nil, lastErr
}

// LookupTXT запрашивает TXT-записи домена
func (d *dnsClient) LookupTXT(domain string) ([]string, error) {
	var lastErr error
	for _, r := range d.resolvers {
		ctx, cancel := context.WithTimeout(context.Background(), dnsLookupTimeout)
		txts, err := r.LookupTXT(ctx, domain)
		cancel()
		if err == nil || isDNSNotFound(err) {
			return txts, err
		}
		lastErr = err
	}
	return nil, lastErr
}

// LookupIP запрашивает IP-адреса хоста
func (d *dnsClient) LookupIP(host string) ([]net.IP, error) {
	var lastErr error
	for _, r := range d.resolvers {
		ctx, cancel := context.WithTimeout(context.Background(), dnsLookupTimeout)
		ips, err := r.LookupIP(ctx, "ip", host)
		cancel()
		if err == nil || isDNSNotFound(err) {
			return ips, err
		}
		lastErr = err
	}
	return nil, lastErr
}

// LookupHost запрашивает A/AAAA записи хоста (используется для RBL)
func (d *dnsClient) LookupHost(host string) ([]string, error) {
	var lastErr error
	for _, r := range d.resolvers {
		ctx, cancel := context.WithTimeout(context.Background(), dnsLookupTimeout)
		addrs, err := r.LookupHost(ctx, host)
		cancel()
		if err == nil || isDNSNotFound(err) {
			return addrs, err
		}
		lastErr = err
	}
	return nil, lastErr
}

