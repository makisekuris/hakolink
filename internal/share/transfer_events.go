package share

// TransferStage describes an admitted HTTP body, including each retry of
// the same logical download. Page views and preflight checks aren't transfers.
type TransferStage uint8

const (
	TransferStarted TransferStage = iota
	TransferProgress
	TransferCompleted
	TransferFailed
)

type TransferEvent struct {
	Stage            TransferStage
	ID               uint64
	Upload           bool
	Name, IP         string
	Bytes            uint64
	Total            int64 // -1 for an upload with unknown length
	SavedPath, Error string
}

// All state is protected by Server.mu. Only wakeups coalesce. Keep both
// edges of even the shortest transfer until the consumer takes them.
type transferWatch struct {
	changed   chan struct{}
	next      uint64
	pending   []TransferEvent
	active    map[uint64]*TransferEvent
	exhausted int
}

// WatchTransfers installs one observer before the server publishes any links.
// Read queued events with TakeTransfers whenever the channel signals a change.
func (s *Server) WatchTransfers() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.watch != nil {
		panic("transfer observer already installed")
	}
	s.watch = &transferWatch{changed: make(chan struct{}, 1), active: make(map[uint64]*TransferEvent)}
	return s.watch.changed
}

func (w *transferWatch) notify() {
	select {
	case w.changed <- struct{}{}:
	default:
	}
}

func (w *transferWatch) start(e TransferEvent) uint64 {
	if w == nil {
		return 0
	}
	w.next++
	e.ID = w.next
	w.pending = append(w.pending, e)
	e.Stage = TransferProgress
	w.active[e.ID] = &e
	w.notify()
	return e.ID
}

func (w *transferWatch) finish(id uint64, savedPath, failure string) {
	e := w.active[id]
	delete(w.active, id)
	e.Stage = TransferCompleted
	e.SavedPath = savedPath
	if failure != "" {
		e.Stage = TransferFailed
		e.Error = failure
	}
	w.pending = append(w.pending, *e)
	w.notify()
}

// TransferBatch pairs events with the server state at the same instant.
// Exhausted counts links that used their allowance since WatchTransfers.
type TransferBatch struct {
	Events                           []TransferEvent
	Active, OpenDownloads, Exhausted int
}

// TakeTransfers optionally samples active transfers after the queued events.
// No serialization or output runs inside the server lock.
func (s *Server) TakeTransfers(progress bool) TransferBatch {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.watch
	batch := TransferBatch{
		Events: w.pending, Active: len(w.active),
		OpenDownloads: len(s.byKey), Exhausted: w.exhausted,
	}
	w.pending = nil
	if progress {
		for _, e := range w.active {
			batch.Events = append(batch.Events, *e)
		}
	}
	return batch
}

// StopIfIdle closes admission only when the observer has seen every event
// and no transfer has started since its last read. The caller still owns Close.
func (s *Server) StopIfIdle() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.watch.pending) > 0 || len(s.watch.active) > 0 {
		return false
	}
	s.closed = true
	return true
}
