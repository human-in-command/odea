package machine

import "time"

const VersionCacheTTL = time.Hour

type VersionCache struct {
	Stamp  func(binary string) (BinaryStamp, bool)
	Now    func() time.Time
	TTL    time.Duration
	last   BinaryStamp
	readAt time.Time
	cached string
	valid  bool
}

func (cache *VersionCache) Reset() {
	cache.last = BinaryStamp{}
	cache.readAt = time.Time{}
	cache.cached = ""
	cache.valid = false
}

func (cache *VersionCache) Seed(binary, version string) bool {
	stampFn := cache.Stamp
	if stampFn == nil {
		stampFn = StampBinary
	}
	nowFn := cache.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	stamp, ok := stampFn(binary)
	if !ok {
		return false
	}
	cache.last = stamp
	cache.readAt = nowFn()
	cache.cached = version
	cache.valid = true
	return true
}

func (cache *VersionCache) Read(binary string, read func() string) string {
	stampFn := cache.Stamp
	if stampFn == nil {
		stampFn = StampBinary
	}
	nowFn := cache.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	ttl := cache.TTL
	if ttl <= 0 {
		ttl = VersionCacheTTL
	}
	current, ok := stampFn(binary)
	if !ok {
		cache.Reset()
		return ""
	}
	now := nowFn()
	if cache.valid && cache.last.Equal(current) && now.Sub(cache.readAt) < ttl {
		return cache.cached
	}
	cache.last = current
	cache.readAt = now
	cache.cached = read()
	cache.valid = true
	return cache.cached
}
