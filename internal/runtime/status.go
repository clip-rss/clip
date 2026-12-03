package runtime

import "time"

type Status struct {
	Database  string
	StartedAt time.Time
	Running   bool
}

func (s *Services) Status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{Database: s.Store.Path(), Running: !s.closing && !s.closed && !s.startedAt.IsZero(), StartedAt: s.startedAt}
}
