package gector

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protowire"
)

func bytesField(number protowire.Number, value []byte) []byte {
	return protowire.AppendBytes(protowire.AppendTag(nil, number, protowire.BytesType), value)
}

func varintField(number protowire.Number, value uint64) []byte {
	return protowire.AppendVarint(protowire.AppendTag(nil, number, protowire.VarintType), value)
}

func tensor(name string, raw []byte) []byte {
	return bytes.Join([][]byte{varintField(1, uint64(len(raw))), varintField(2, 3), bytesField(8, []byte(name)), bytesField(tensorRawData, raw)}, nil)
}

func fields(t *testing.T, message []byte, number protowire.Number) [][]byte {
	t.Helper()
	var values [][]byte
	require.NoError(t, eachField(message, func(n protowire.Number, field, value []byte) error {
		if n == number {
			if value == nil {
				value = field
			}
			values = append(values, value)
		}
		return nil
	}))
	return values
}

func TestWriteMappedModelMovesOnlyLargeWeights(t *testing.T) {
	large := [][]byte{bytes.Repeat([]byte{1, 2, 3}, 1000), bytes.Repeat([]byte{9}, 20000)}
	small := tensor("small", []byte{7, 7})
	node := []byte("node")
	graph := bytes.Join([][]byte{
		bytesField(1, node),
		bytesField(graphInitializer, tensor("a", large[0])),
		bytesField(graphInitializer, small),
		bytesField(graphInitializer, tensor("b", large[1])),
	}, nil)
	model := bytes.Join([][]byte{varintField(1, 8), bytesField(modelGraph, graph), bytesField(8, []byte("opset"))}, nil)
	dir := t.TempDir()
	input, output := filepath.Join(dir, "in.onnx"), filepath.Join(dir, mappedModelFile)
	require.NoError(t, os.WriteFile(input, model, 0o600))

	require.NoError(t, WriteMappedModel(input, dir))

	converted, err := os.ReadFile(output)
	require.NoError(t, err)
	data, err := os.ReadFile(output + ".data")
	require.NoError(t, err)
	require.Equal(t, fields(t, model, 1), fields(t, converted, 1))
	require.Equal(t, fields(t, model, 8), fields(t, converted, 8))
	convertedGraph := fields(t, converted, modelGraph)[0]
	require.Equal(t, [][]byte{node}, fields(t, convertedGraph, 1))
	tensors := fields(t, convertedGraph, graphInitializer)
	require.Len(t, tensors, 3)
	require.Equal(t, small, tensors[1])

	for i, converted := range [][]byte{tensors[0], tensors[2]} {
		require.Empty(t, fields(t, converted, tensorRawData))
		require.Equal(t, [][]byte{varintField(tensorDataLocation, locationExternal)}, fields(t, converted, tensorDataLocation))
		entries := map[string]string{}
		for _, entry := range fields(t, converted, tensorExternalData) {
			entries[string(fields(t, entry, entryKey)[0])] = string(fields(t, entry, entryValue)[0])
		}
		require.Equal(t, "model.mapped.onnx.data", entries["location"])
		offset, err := strconv.Atoi(entries["offset"])
		require.NoError(t, err)
		length, err := strconv.Atoi(entries["length"])
		require.NoError(t, err)
		require.Zero(t, offset%alignment)
		require.Equal(t, large[i], data[offset:offset+length])
	}
}

func TestWriteMappedModelRejectsUnusableModels(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string][]byte{
		"truncated":  bytesField(modelGraph, make([]byte, 100))[:50],
		"no weights": varintField(1, 8),
	} {
		input := filepath.Join(dir, "in.onnx")
		require.NoError(t, os.WriteFile(input, content, 0o600))
		require.Error(t, WriteMappedModel(input, dir), name)
	}
}
