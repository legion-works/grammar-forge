//go:build cgo

package harperffi

import (
	"runtime"
	"sync"
)

// harperThread starts the one OS thread that parses all documents. harper-core
// keeps a neural chunker, its cache, and a spelling automaton in thread-local
// storage. Go can run each cgo call on a different OS thread. Without this
// thread, each of them builds and keeps its own copy.
var harperThread = sync.OnceValue(func() chan<- func() {
	calls := make(chan func())
	go func() {
		runtime.LockOSThread()
		for call := range calls {
			call()
		}
	}()
	return calls
})

// onHarperThread runs call on the harper thread and waits for its end. A panic
// continues in the goroutine of the caller, which can recover from it.
func onHarperThread(call func()) {
	done := make(chan struct{})
	var panicked any
	harperThread() <- func() {
		defer close(done)
		defer func() { panicked = recover() }()
		call()
	}
	<-done
	if panicked != nil {
		panic(panicked)
	}
}
