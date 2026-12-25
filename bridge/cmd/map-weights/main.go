// Command map-weights makes the mapped model files for GF_GECTOR_LOW_MEMORY.
//
// Usage: map-weights MODEL.onnx OUTPUT_DIRECTORY
package main

import (
	"fmt"
	"os"

	"github.com/grammarforge/bridge/internal/gector"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "Usage: map-weights MODEL.onnx OUTPUT_DIRECTORY")
		os.Exit(2)
	}
	if err := gector.WriteMappedModel(os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "map-weights:", err)
		os.Exit(1)
	}
}
