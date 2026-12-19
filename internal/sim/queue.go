package sim

import "container/heap"

// eventQueue is the Future Event Set: the pending events, kept as a binary
// min-heap so the next event to execute is always at index 0.
type eventQueue struct {
	heap  eventHeap
	index map[EventID]*entry // pending entries by ID, for cancellation
}

// entry couples an event's public description with its callback. The queue
// owns the entry only while the event is pending.
type entry struct {
	ev  Event
	fn  Callback
	pos int // current position in the heap
}

// eventHeap orders entries by timestamp, then by event ID. IDs increase with
// scheduling order, so events with the same timestamp leave in FIFO order.
type eventHeap []*entry

func (h eventHeap) Len() int { return len(h) }

func (h eventHeap) Less(i, j int) bool {
	if h[i].ev.Time != h[j].ev.Time {
		return h[i].ev.Time < h[j].ev.Time
	}
	return h[i].ev.ID < h[j].ev.ID
}

func (h eventHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].pos = i
	h[j].pos = j
}

func (h *eventHeap) Push(x any) {
	e := x.(*entry)
	e.pos = len(*h)
	*h = append(*h, e)
}

func (h *eventHeap) Pop() any {
	old := *h
	n := len(old)
	e := old[n-1]
	old[n-1] = nil // let the array release the entry
	*h = old[:n-1]
	return e
}

func (q *eventQueue) len() int { return len(q.heap) }

func (q *eventQueue) push(e *entry) {
	heap.Push(&q.heap, e)
	q.index[e.ev.ID] = e
}

// peek returns the event that executes next, if any.
func (q *eventQueue) peek() (*entry, bool) {
	if len(q.heap) == 0 {
		return nil, false
	}
	return q.heap[0], true
}

func (q *eventQueue) pop() *entry {
	e := heap.Pop(&q.heap).(*entry)
	delete(q.index, e.ev.ID)
	return e
}

// remove takes the pending event with the given ID out of the queue. It
// reports whether such an event was pending.
func (q *eventQueue) remove(id EventID) bool {
	e, ok := q.index[id]
	if !ok {
		return false
	}
	heap.Remove(&q.heap, e.pos)
	delete(q.index, id)
	return true
}
