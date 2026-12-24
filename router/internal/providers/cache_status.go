package providers

import "time"

// CacheStatus exposes only times relative to the current instant.
// No call to access() or network is allowed here.
func (c *Client) CacheStatus() (int64, int64, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token == "" {
		return 0, 0, c.refresh != nil
	}
	ttl := max(0, int64(c.expiry.Sub(c.now())/time.Second))
	return ttl, max(0, ttl-120), c.refresh != nil
}
