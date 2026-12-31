package api

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/arazshirafkan/Wanger-blockchain/gateway/internal/store"
)

// limiter gives each client its own allowance. It remembers a limited number of clients, so nobody can fill the memory.
type limiter struct {
	mu      sync.Mutex
	clients map[string]*allowance
}

type allowance struct {
	*rate.Limiter
	seen time.Time
}

const maxClients = 50_000

func (l *limiter) allow(client string, perSecond float64) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.clients[client]
	if a == nil {
		if len(l.clients) >= maxClients {
			for name, old := range l.clients {
				if time.Since(old.seen) > time.Minute {
					delete(l.clients, name)
				}
			}
			if len(l.clients) >= maxClients {
				return false // so many addresses in one minute are an attack; the known ones go on
			}
		}
		a = &allowance{Limiter: rate.NewLimiter(rate.Limit(perSecond), max(1, int(2*perSecond)))}
		l.clients[client] = a
	}
	a.seen = time.Now()
	return a.Allow()
}

// ClientAddress returns who asks. X-Forwarded-For counts only if one of our own proxies wrote it.
func ClientAddress(r *http.Request, proxies []netip.Prefix) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	own := func(s string) bool {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			return false
		}
		for _, p := range proxies {
			if p.Contains(ip.Unmap()) {
				return true
			}
		}
		return false
	}
	// From the right: the first address that is not ours is the client. Everything left of it can be invented.
	chain := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
	for i := len(chain) - 1; i >= 0 && own(host); i-- {
		next := strings.TrimSpace(chain[i])
		if _, err := netip.ParseAddr(next); err != nil {
			break
		}
		host = next
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	if ip = ip.Unmap(); ip.Is6() { // one customer usually owns a /64
		if p, err := ip.Prefix(64); err == nil {
			return p.String()
		}
	}
	return ip.String()
}

// usageCounter collects counts in memory and writes them from time to time.
type usageCounter struct {
	mu     sync.Mutex
	counts map[int64]*[2]int64
}

func (u *usageCounter) add(id int64, failed bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := u.counts[id]
	if c == nil {
		c = new([2]int64)
		u.counts[id] = c
	}
	c[0]++
	if failed {
		c[1]++
	}
}

func (u *usageCounter) flush(ctx context.Context, s *store.Store, log *slog.Logger) {
	u.mu.Lock()
	counts := u.counts
	u.counts = map[int64]*[2]int64{}
	u.mu.Unlock()
	day := time.Now().UTC().Format(time.DateOnly)
	for id, c := range counts {
		if err := s.AddUsage(ctx, id, day, c[0], c[1]); err != nil {
			log.Error("usage was not written", "key", id, "requests", c[0], "error", err)
		}
	}
}
