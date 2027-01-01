// 单实例写锁与目录身份核对测试。Single-writer locks and directory identity checks tests.

package location

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func setupFolder(t *testing.T) (string, string) {
	t.Helper()
	base := t.TempDir()
	settings, path := filepath.Join(base, "设置"), filepath.Join(base, "家庭 档案")
	if err := Save(settings, path, ""); err != nil {
		t.Fatal(err)
	}
	return settings, path
}

func TestWriterIsPerFolder(t *testing.T) {
	settings, path := setupFolder(t)
	other, _ := setupFolder(t)
	a, err := Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	b, err := Acquire(other)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	f, err := Load(settings)
	if err != nil || f.Path != path {
		t.Fatal("reading settings must not need a writer")
	}
	second := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(settings, "location.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(second, "location.json"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{settings, second} {
		if w, err := Acquire(dir); !errors.Is(err, ErrBusy) || w != nil {
			t.Fatalf("duplicate %v, %v", w, err)
		}
	}
	if err := Save(settings, path, f.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("changed an active location: %v", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	next, err := Acquire(second)
	if err != nil {
		t.Fatal(err)
	}
	defer next.Close()
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Acquire(settings); !errors.Is(err, ErrBusy) {
		t.Fatalf("stale close released new writer: %v", err)
	}
	entries, err := os.ReadDir(path)
	if err != nil || len(entries) != 1 || entries[0].Name() != marker {
		t.Fatal("unexpected lock or probe file")
	}
}

func TestWriterRejectsUnverifiedFolder(t *testing.T) {
	if w, err := Acquire(t.TempDir()); w != nil || !errors.Is(err, ErrUnconfigured) {
		t.Fatal("missing settings allowed")
	}
	settings, path := setupFolder(t)
	if err := os.WriteFile(filepath.Join(path, marker), []byte("00000000000000000000000000000000"), 0600); err != nil {
		t.Fatal(err)
	}
	if w, err := Acquire(settings); err == nil || w != nil {
		t.Fatal("wrong identity allowed")
	}
	if err := os.Rename(path, path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if w, err := Acquire(settings); err == nil || w != nil {
		t.Fatal("missing directory allowed")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("missing directory was recreated")
	}
}

func TestWriterProcess(t *testing.T) {
	if settings := os.Getenv("HOMEMEMO_TEST_WRITER"); settings != "" {
		w, err := Acquire(settings)
		if err != nil {
			t.Fatal(err)
		}
		defer w.Close()
		fmt.Println("locked")
		_, _ = bufio.NewReader(os.Stdin).ReadByte()
		return
	}
	settings, _ := setupFolder(t)
	for _, mode := range []string{"exit", "crash"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWriterProcess$")
			cmd.Env = append(os.Environ(), "HOMEMEMO_TEST_WRITER="+settings)
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer stdin.Close()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if cmd.ProcessState == nil {
					cancel()
					_ = cmd.Wait()
				}
			}()
			line, err := bufio.NewReader(stdout).ReadString('\n')
			if err != nil || line != "locked\n" {
				t.Fatalf("child startup: %q %v", line, err)
			}
			if _, err := Acquire(settings); !errors.Is(err, ErrBusy) {
				t.Fatalf("second process: %v", err)
			}
			if mode == "crash" {
				if err := cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			} else if err := stdin.Close(); err != nil {
				t.Fatal(err)
			}
			err = cmd.Wait()
			if ctx.Err() != nil || (err == nil) != (mode == "exit") {
				t.Fatalf("child termination: %v", err)
			}
			w, err := Acquire(settings)
			if err != nil {
				t.Fatalf("reopen: %v", err)
			}
			if err := w.Close(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWriterRefusesReadOnlyMarker(t *testing.T) {
	settings, path := setupFolder(t)
	name := filepath.Join(path, marker)
	if err := os.Chmod(name, 0400); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(name, 0600)
	if os.Geteuid() != 0 {
		if w, err := Acquire(settings); w != nil || err == nil || errors.Is(err, ErrBusy) {
			t.Fatal("read-only marker accepted or reported as busy")
		}
	}
	if err := os.Chmod(name, 0600); err != nil {
		t.Fatal(err)
	}
	w, err := Acquire(settings)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
}

func TestWriterConcurrentAcquisition(t *testing.T) {
	settings, _ := setupFolder(t)
	const n = 12
	type result struct {
		writer *Writer
		err    error
	}
	results := make(chan result, n)
	start := make(chan struct{})
	for i := 0; i < n; i++ {
		go func() { <-start; w, err := Acquire(settings); results <- result{w, err} }()
	}
	close(start)
	count := 0
	for i := 0; i < n; i++ {
		r := <-results
		if r.writer != nil {
			count++
			defer r.writer.Close()
		} else if !errors.Is(r.err, ErrBusy) {
			t.Errorf("unexpected result: %v", r.err)
		}
	}
	if count != 1 {
		t.Fatalf("concurrent winners: %d", count)
	}
}
