package risk

import (
	"net/netip"
	"sync"
	"time"
)

// counterSet 是风控自动封禁用的有界内存计数器：按 IP 记录窗口内出现过的不同用户。
// 它不依赖 Redis，进程重启后计数清零；持久化的封禁结果仍在 v2_ip_blacklist 中。
type counterSet struct {
	mu       sync.Mutex
	buckets  map[netip.Addr]*counterBucket
	maxIPs   int
	maxUsers int
	now      func() time.Time
}

type counterBucket struct {
	expires time.Time
	users   map[int64]struct{}
}

func newCounterSet(maxIPs, maxUsers int, now func() time.Time) *counterSet {
	if maxIPs <= 0 {
		maxIPs = 50000
	}
	if maxUsers <= 0 {
		maxUsers = 64
	}
	if now == nil {
		now = time.Now
	}
	return &counterSet{buckets: make(map[netip.Addr]*counterBucket), maxIPs: maxIPs, maxUsers: maxUsers, now: now}
}

// Add 记录一次访问并返回窗口内的不同用户数。达到 maxUsers 后不再扩大单个 IP 的集合，
// 因此内存有上界；maxIPs 用满时先清理过期项，再淘汰一个旧桶。
func (c *counterSet) Add(ip netip.Addr, userID int64, window time.Duration) int {
	if !ip.IsValid() || userID <= 0 {
		return 0
	}
	ip = ip.Unmap()
	if window <= 0 {
		window = 24 * time.Hour
	}
	now := c.now()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.buckets) >= c.maxIPs {
		c.sweepLocked(now)
		if len(c.buckets) >= c.maxIPs {
			for k := range c.buckets {
				delete(c.buckets, k)
				break
			}
		}
	}
	b := c.buckets[ip]
	if b == nil || !now.Before(b.expires) {
		b = &counterBucket{expires: now.Add(window), users: make(map[int64]struct{})}
		c.buckets[ip] = b
	}
	if _, ok := b.users[userID]; !ok && len(b.users) < c.maxUsers {
		b.users[userID] = struct{}{}
	}
	return len(b.users)
}

// Reset 清除单个 IP 的计数。管理员解封时使用。
func (c *counterSet) Reset(ip netip.Addr) {
	if !ip.IsValid() {
		return
	}
	c.mu.Lock()
	delete(c.buckets, ip.Unmap())
	c.mu.Unlock()
}

// ResetPrefix 清除 CIDR 内所有 IP 的计数。
func (c *counterSet) ResetPrefix(prefix netip.Prefix) {
	if !prefix.IsValid() {
		return
	}
	c.mu.Lock()
	for ip := range c.buckets {
		if prefix.Contains(ip) {
			delete(c.buckets, ip)
		}
	}
	c.mu.Unlock()
}

func (c *counterSet) Sweep() {
	c.mu.Lock()
	c.sweepLocked(c.now())
	c.mu.Unlock()
}

func (c *counterSet) sweepLocked(now time.Time) {
	for ip, b := range c.buckets {
		if !now.Before(b.expires) {
			delete(c.buckets, ip)
		}
	}
}

func (c *counterSet) Len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.buckets)
}
