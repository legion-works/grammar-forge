//go:build cgo

package harperffi

import (
	"context"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"testing"

	"github.com/grammarforge/bridge/internal/correction"
)

// peakMemoryMB gives the largest resident set size of the process until now.
func peakMemoryMB(t *testing.T) int64 {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "darwin" {
		return usage.Maxrss >> 20 // bytes
	}
	return usage.Maxrss >> 10 // KiB
}

// Go can start each cgo call on a different OS thread, and harper-core keeps
// large data in each thread that parses a document.
func TestCorrectMemoryDoesNotGrowWithCallerThreads(t *testing.T) {
	h := New()
	defer h.Close()
	check := func(text string) {
		got, err := h.Correct(context.Background(), correction.Request{Text: text})
		if err != nil || len(got) == 0 {
			t.Errorf("Correct(%q) = %v, %v; want a suggestion", text, got, err)
		}
	}
	check("I ate an appple.")
	before := peakMemoryMB(t)

	const callers = 12
	var ready, done sync.WaitGroup
	ready.Add(callers)
	for i := range callers {
		done.Go(func() {
			// Each caller keeps its own OS thread until all callers have one.
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()
			ready.Done()
			ready.Wait()
			check(fmt.Sprintf("I ate %d appples.", i))
		})
	}
	done.Wait()

	growth := peakMemoryMB(t) - before
	t.Logf("growth with %d caller threads: %d MB", callers, growth)
	if growth > 20 {
		t.Errorf("memory grew by %d MB with %d caller threads, want at most 20 MB", growth, callers)
	}
}

func TestCorrectMemoryStaysLowForManyDifferentTexts(t *testing.T) {
	h := New()
	defer h.Close()
	check := func(i int) {
		text := fmt.Sprintf("I saw %d dogs, and they are %d years old.", i, i*7)
		if _, err := h.Correct(context.Background(), correction.Request{Text: text}); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 200 {
		check(i)
	}
	before := peakMemoryMB(t)
	for i := range 1500 {
		check(1000 + i)
	}

	growth := peakMemoryMB(t) - before
	t.Logf("growth with 1500 more texts: %d MB", growth)
	if growth > 30 {
		t.Errorf("memory grew by %d MB with 1500 more texts, want at most 30 MB", growth)
	}
}
