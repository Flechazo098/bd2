package conditions

// CompletionCounts counts distinct verified tasks within one caller-selected
// scope and period. Callers choose reached targets or received rewards as their
// evidence; event opening days and regular reset calendars remain caller policy.
type CompletionCounts[K comparable] struct {
	tasks  map[K]uint64
	groups map[uint64]uint64
}

func (c *CompletionCounts[K]) Add(task K, group uint64) {
	if _, exists := c.tasks[task]; exists {
		return
	}
	if c.tasks == nil {
		c.tasks = map[K]uint64{}
		c.groups = map[uint64]uint64{}
	}
	c.tasks[task] = group
	c.groups[group]++
}

func (c *CompletionCounts[K]) Count(group uint64) uint64 { return c.groups[group] }

func (c *CompletionCounts[K]) CountExcluding(group uint64, task K) uint64 {
	count := c.Count(group)
	if found, exists := c.tasks[task]; exists && found == group {
		count--
	}
	return count
}
