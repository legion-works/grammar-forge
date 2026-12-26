//go:build cgo && ORT

package gector

/*
#include <stdlib.h>
#ifdef __GLIBC__
#include <malloc.h>
static void release_free_memory(void) { malloc_trim(0); }
#else
static void release_free_memory(void) {}
#endif
*/
import "C"

// releaseFreeMemory gives the memory that ONNX Runtime used only for the load
// of the model back to the system. glibc keeps it in the arenas of its threads:
// 0 to 700 MB, different at each start.
func releaseFreeMemory() {
	C.release_free_memory()
}
