package remote

import "github.com/cockroachdb/errors"

type ResourceCounts struct {
	Pending          int `json:"pending"`
	Desktops         int `json:"desktops"`
	ActiveDesktops   int `json:"activeDesktops"`
	FilePanels       int `json:"filePanels"`
	ActiveFilePanels int `json:"activeFilePanels"`
	Transfers        int `json:"transfers"`
}

func (s *Service) Counts() ResourceCounts {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := ResourceCounts{Pending: len(s.pending), Desktops: len(s.desktops), FilePanels: len(s.files)}
	for _, d := range s.desktops {
		d.mu.Lock()
		if !d.ended {
			r.ActiveDesktops++
		}
		d.mu.Unlock()
	}
	for _, f := range s.files {
		if f.Status().Connected {
			r.ActiveFilePanels++
		}
		for _, j := range f.Transfers() {
			if j.State == "running" {
				r.Transfers++
			}
		}
	}
	return r
}

func (s *Service) observeFiles(id string, f *Files) {
	f.mu.Lock()
	f.journal = s.journal
	f.reference = id
	f.mu.Unlock()
	go func() {
		<-f.done
		f.mu.Lock()
		failure := f.failure
		f.mu.Unlock()
		var err error
		if failure != "" {
			err = errors.New(failure)
		}
		s.journal.Record("ended", f.Protocol(), id, err, 0)
	}()
}
