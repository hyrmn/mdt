package viewer

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWatchRendersSavedChanges(t *testing.T) {
	tests := []struct {
		name string
		save func(t *testing.T, path string)
	}{
		{
			name: "direct write",
			save: func(t *testing.T, path string) {
				t.Helper()
				if err := os.WriteFile(path, []byte("updated"), 0o600); err != nil {
					t.Fatalf("write Markdown file: %v", err)
				}
			},
		},
		{
			name: "atomic replacement",
			save: func(t *testing.T, path string) {
				t.Helper()
				temporary := filepath.Join(filepath.Dir(path), "replacement.md")
				if err := os.WriteFile(temporary, []byte("updated"), 0o600); err != nil {
					t.Fatalf("write replacement file: %v", err)
				}
				if err := os.Rename(temporary, path); err != nil {
					t.Fatalf("replace Markdown file: %v", err)
				}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "document.md")
			if err := os.WriteFile(path, []byte("initial"), 0o600); err != nil {
				t.Fatalf("write Markdown file: %v", err)
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			renders := make(chan string, 16)
			renderErrors := make(chan error, 4)
			watchResult := make(chan error, 1)
			go func() {
				watchResult <- Watch(ctx, path, func() error {
					content, err := os.ReadFile(path)
					if err != nil {
						return err
					}
					renders <- string(content)
					return nil
				}, func(err error) {
					renderErrors <- err
				})
			}()

			waitForRender(t, renders, renderErrors, watchResult, "initial")
			test.save(t, path)
			waitForRender(t, renders, renderErrors, watchResult, "updated")

			cancel()
			select {
			case err := <-watchResult:
				if err != nil {
					t.Fatalf("Watch() error = %v", err)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("Watch() did not stop after cancellation")
			}
		})
	}
}

func waitForRender(t *testing.T, renders <-chan string, renderErrors <-chan error, watchResult <-chan error, want string) {
	t.Helper()
	timer := time.NewTimer(5 * time.Second)
	defer timer.Stop()
	for {
		select {
		case got := <-renders:
			if got == want {
				return
			}
		case err := <-renderErrors:
			t.Fatalf("Watch() reported a render error: %v", err)
		case err := <-watchResult:
			t.Fatalf("Watch() stopped before rendering %q: %v", want, err)
		case <-timer.C:
			t.Fatalf("timed out waiting for render containing %q", want)
		}
	}
}
