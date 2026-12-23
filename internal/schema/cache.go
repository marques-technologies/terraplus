package schema

import (
	"bytes"
	"context"
	"sync"
)

// Cache keeps the schema of one module in memory, for processes that answer many
// lookups. It loads again when the lock file changes.
type Cache struct {
	Dir string
	Run Runner

	mu   sync.Mutex
	lock []byte
	ix   *Index
}

// Load returns the schema for the current lock file. Errors are not kept.
func (c *Cache) Load(ctx context.Context) (*Index, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	lock, err := ReadLock(c.Dir)
	if err != nil {
		return nil, err
	}
	if c.ix != nil && bytes.Equal(c.lock, lock.raw) {
		return c.ix, nil
	}
	ix, err := load(ctx, c.Dir, lock, c.Run)
	if err != nil {
		return nil, err
	}
	c.lock, c.ix = lock.raw, ix
	return ix, nil
}
