// Package memuse reads how much memory the app takes, as the system counts
// it and as Go does. A read takes a few microseconds.
package memuse

import "runtime/metrics"

// Use is how much memory the app takes, in bytes.
type Use struct {
	// Private is what the app alone holds in memory, the number the
	// system's own monitor shows: Task Manager, Activity Monitor.
	Private uint64
	// Shared is that Private counts what the app shares with others too, as
	// on a Windows that doesn't tell them apart: more than Task Manager's.
	Shared bool
	// Commit is what the system promised the app, in memory or not; 0
	// where the system doesn't say. Taking pages out of memory lowers
	// Private and leaves this.
	Commit uint64
	// GoUsed is what Go's objects and stacks take, GoFree what Go keeps
	// for the next ones. Both are part of the above.
	GoUsed, GoFree uint64
}

// Total is Commit, or Private where the system has none.
func (u Use) Total() uint64 {
	if u.Commit > 0 {
		return u.Commit
	}
	return u.Private
}

// Read reads it now.
func Read() Use {
	var u Use
	u.Private, u.Commit, u.Shared = process()
	s := []metrics.Sample{
		{Name: "/memory/classes/total:bytes"},
		{Name: "/memory/classes/heap/released:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(s)
	for _, x := range s {
		if x.Value.Kind() != metrics.KindUint64 {
			return u
		}
	}
	u.GoFree = s[2].Value.Uint64()
	u.GoUsed = s[0].Value.Uint64() - s[1].Value.Uint64() - u.GoFree
	return u
}
