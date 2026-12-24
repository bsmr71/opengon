package watcher

import (
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"opengon/internal/config"
)

// Watcher monitors www/ for added or removed project folders without OS inotify limits.
type Watcher struct {
	mu       sync.Mutex
	cfgMgr   *config.Manager
	stopCh   chan struct{}
	running  bool
	lastSnap string
	onChange func()
}

func NewWatcher(cfgMgr *config.Manager, onChange func()) *Watcher {
	return &Watcher{
		cfgMgr:   cfgMgr,
		onChange: onChange,
	}
}

func (w *Watcher) Start() {
	w.mu.Lock()
	if w.running {
		w.mu.Unlock()
		return
	}
	w.running = true
	w.stopCh = make(chan struct{})
	w.lastSnap = w.snapshot()
	stopCh := w.stopCh
	w.mu.Unlock()

	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				snap := w.snapshot()
				w.mu.Lock()
				changed := snap != w.lastSnap
				if changed {
					w.lastSnap = snap
				}
				cb := w.onChange
				w.mu.Unlock()
				if changed && cb != nil {
					cb()
				}
			}
		}
	}()
}

func (w *Watcher) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	close(w.stopCh)
	w.mu.Unlock()
}

func (w *Watcher) snapshot() string {
	dir := w.cfgMgr.Get().WWWDir
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}
