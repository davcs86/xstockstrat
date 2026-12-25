package backfill

import "sync"

// cancelSet names the canceled jobs whose runner has not yet noticed. It is correct only for a
// single service instance, and only because CancelBackfill adds a job before writing CANCELED (INGEST-10).
type cancelSet struct {
	mu   sync.Mutex
	jobs map[string]struct{}
}

func (c *cancelSet) add(jobID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.jobs == nil {
		c.jobs = map[string]struct{}{}
	}
	c.jobs[jobID] = struct{}{}
}

func (c *cancelSet) has(jobID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.jobs[jobID]
	return ok
}

// take reports whether the job is canceled and forgets it.
func (c *cancelSet) take(jobID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.jobs[jobID]
	delete(c.jobs, jobID)
	return ok
}
