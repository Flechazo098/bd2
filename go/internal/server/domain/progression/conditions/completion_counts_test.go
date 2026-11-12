package conditions

import "testing"

func TestCompletionCountsDeduplicateIdentityAndExcludeOnlyItsGroup(t *testing.T) {
	var counts CompletionCounts[string]
	if counts.Count(1) != 0 || counts.CountExcluding(1, "missing") != 0 {
		t.Fatal("empty completion set contains tasks")
	}
	counts.Add("first", 1)
	counts.Add("first", 1)
	counts.Add("second", 1)
	counts.Add("other", 2)
	if counts.Count(1) != 2 || counts.Count(2) != 1 {
		t.Fatal("repeated task identity or another group changed its distinct count")
	}
	if counts.CountExcluding(1, "first") != 1 || counts.CountExcluding(1, "other") != 2 || counts.CountExcluding(1, "missing") != 2 {
		t.Fatal("excluding an aggregate removed another group's task or an absent task")
	}
	if counts.Count(1) != 2 {
		t.Fatal("exclusion mutated the shared completion set")
	}
}
