package api

import (
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// limiter menghitung percobaan per kunci dalam jendela waktu tetap.
type limiter struct {
	mu   sync.Mutex
	hits map[string]*window
}

type window struct {
	count int
	until time.Time
}

const maxKeys = 50_000

func (l *limiter) allow(key string, max int, per time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	w := l.hits[key]
	if w == nil || now.After(w.until) {
		if len(l.hits) >= maxKeys {
			l.shrink(now)
		}
		w = &window{until: now.Add(per)}
		l.hits[key] = w
	}
	w.count++
	return w.count <= max
}

func (l *limiter) reset(key string) {
	l.mu.Lock()
	delete(l.hits, key)
	l.mu.Unlock()
}

// shrink menjaga memori tetap terbatas walau diserang dari banyak alamat.
func (l *limiter) shrink(now time.Time) {
	for k, w := range l.hits {
		if now.After(w.until) {
			delete(l.hits, k)
		}
	}
	for k := range l.hits {
		if len(l.hits) < maxKeys*9/10 {
			return
		}
		delete(l.hits, k)
	}
}

// clientIP hanya mempercayai X-Forwarded-For dari proxy yang dikonfigurasi.
func clientIP(r *http.Request, trusted []netip.Prefix) string {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return "unknown"
	}
	ip := ap.Addr().Unmap()
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0 && isTrusted(ip, trusted); i-- {
		next, err := netip.ParseAddr(strings.TrimSpace(hops[i]))
		if err != nil {
			break
		}
		ip = next.Unmap()
	}
	if ip.Is6() { // satu pelanggan umumnya memegang satu blok /64 penuh
		p, _ := ip.WithZone("").Prefix(64)
		return p.String()
	}
	return ip.String()
}

func isTrusted(ip netip.Addr, trusted []netip.Prefix) bool {
	for _, p := range trusted {
		if p.Contains(ip) {
			return true
		}
	}
	return false
}
