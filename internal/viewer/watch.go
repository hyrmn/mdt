package viewer

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"github.com/fsnotify/fsnotify"
)

const watchDebounce = 75 * time.Millisecond

// Watch watches path and invokes render immediately and after saved changes.
// Later render and watcher errors are passed to reportError without stopping
// the watch. Watching the parent directory also supports atomic-save editors.
func Watch(ctx context.Context, path string, render func() error, reportError func(error)) error {
	absolutePath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolve %s: %w", path, err)
	}

	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return fmt.Errorf("create file watcher: %w", err)
	}
	defer watcher.Close()

	if err := watcher.Add(filepath.Dir(absolutePath)); err != nil {
		return fmt.Errorf("watch %s: %w", path, err)
	}
	if err := render(); err != nil {
		return err
	}

	var timer *time.Timer
	var debounce <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case event, ok := <-watcher.Events:
			if !ok {
				return nil
			}
			if filepath.Clean(event.Name) != absolutePath || !isSaveEvent(event) {
				continue
			}
			if debounce == nil {
				timer = time.NewTimer(watchDebounce)
				debounce = timer.C
			}
		case <-debounce:
			debounce = nil
			timer = nil
			if err := render(); err != nil {
				reportError(err)
			}
		case err, ok := <-watcher.Errors:
			if !ok {
				return nil
			}
			reportError(fmt.Errorf("watch %s: %w", path, err))
		}
	}
}

func isSaveEvent(event fsnotify.Event) bool {
	return event.Has(fsnotify.Write) || event.Has(fsnotify.Create) || event.Has(fsnotify.Rename)
}
