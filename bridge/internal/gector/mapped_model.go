package gector

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"

	"google.golang.org/protobuf/encoding/protowire"
)

// WriteMappedModel makes these files.
const (
	mappedModelFile = "model.mapped.onnx"
	mappedDataFile  = mappedModelFile + ".data"
)

// WriteMappedModel writes a copy of an ONNX model with its weights in a separate
// data file to dir. ONNX Runtime maps the data file and does not copy it. The
// system can then remove the pages from memory and read them again from the disk.
func WriteMappedModel(modelPath, dir string) (err error) {
	model, err := os.ReadFile(modelPath) //nolint:gosec // The operator gives the path.
	if err != nil {
		return err
	}
	data, err := os.Create(filepath.Join(dir, mappedDataFile)) //nolint:gosec // The operator gives the path.
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, data.Close()) }()
	w := &weights{out: bufio.NewWriter(data)}
	converted, err := w.moveFrom(model)
	if err != nil {
		return err
	}
	if w.count == 0 {
		return errors.New("the model has no weights to move")
	}
	if err := w.out.Flush(); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, mappedModelFile), converted, 0o600)
}

// Field numbers from onnx.proto3.
const (
	modelGraph         = 7
	graphInitializer   = 5
	tensorRawData      = 9
	tensorExternalData = 13
	tensorDataLocation = 14
	entryKey           = 1
	entryValue         = 2
	locationExternal   = 1
)

const (
	// Small tensors stay in the model, because ONNX Runtime reads shapes and
	// quantization parameters while it optimizes the graph.
	minExternalBytes = 1024
	// The largest page size of the supported systems.
	alignment = 16384
)

type weights struct {
	out    *bufio.Writer
	offset int
	count  int
}

// moveFrom gives the model without its large weights and writes the weights to w.out.
func (w *weights) moveFrom(model []byte) ([]byte, error) {
	return rewrite(model, modelGraph, func(graph []byte) ([]byte, error) {
		return rewrite(graph, graphInitializer, w.moveTensor)
	})
}

func (w *weights) moveTensor(tensor []byte) ([]byte, error) {
	var raw []byte
	rest, err := filter(tensor, func(number protowire.Number, value []byte) bool {
		if number == tensorRawData {
			raw = value
			return false
		}
		return true
	})
	if err != nil {
		return nil, err
	}
	if len(raw) < minExternalBytes {
		return tensor, nil
	}
	if padding := -w.offset & (alignment - 1); padding > 0 {
		if _, err := io.CopyN(w.out, zeros{}, int64(padding)); err != nil {
			return nil, err
		}
		w.offset += padding
	}
	if _, err := w.out.Write(raw); err != nil {
		return nil, err
	}
	for _, entry := range [][2]string{
		{"location", mappedDataFile},
		{"offset", strconv.Itoa(w.offset)},
		{"length", strconv.Itoa(len(raw))},
	} {
		var message []byte
		message = protowire.AppendTag(message, entryKey, protowire.BytesType)
		message = protowire.AppendString(message, entry[0])
		message = protowire.AppendTag(message, entryValue, protowire.BytesType)
		message = protowire.AppendString(message, entry[1])
		rest = protowire.AppendTag(rest, tensorExternalData, protowire.BytesType)
		rest = protowire.AppendBytes(rest, message)
	}
	rest = protowire.AppendTag(rest, tensorDataLocation, protowire.VarintType)
	rest = protowire.AppendVarint(rest, locationExternal)
	w.offset += len(raw)
	w.count++
	return rest, nil
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// rewrite replaces the value of each message field with the given number.
func rewrite(message []byte, number protowire.Number, replace func([]byte) ([]byte, error)) ([]byte, error) {
	var out []byte
	err := eachField(message, func(n protowire.Number, field, value []byte) error {
		if n != number || value == nil {
			out = append(out, field...)
			return nil
		}
		replaced, err := replace(value)
		if err != nil {
			return err
		}
		out = protowire.AppendTag(out, n, protowire.BytesType)
		out = protowire.AppendBytes(out, replaced)
		return nil
	})
	return out, err
}

// filter gives the message without the fields that keep rejects.
func filter(message []byte, keep func(protowire.Number, []byte) bool) ([]byte, error) {
	var out []byte
	err := eachField(message, func(n protowire.Number, field, value []byte) error {
		if keep(n, value) {
			out = append(out, field...)
		}
		return nil
	})
	return out, err
}

// eachField calls visit with the full bytes of each field. The value is nil if
// the field does not have the wire type for bytes.
func eachField(message []byte, visit func(number protowire.Number, field, value []byte) error) error {
	for len(message) > 0 {
		number, wireType, tagLength := protowire.ConsumeTag(message)
		if tagLength < 0 {
			return protowire.ParseError(tagLength)
		}
		valueLength := protowire.ConsumeFieldValue(number, wireType, message[tagLength:])
		if valueLength < 0 {
			return protowire.ParseError(valueLength)
		}
		var value []byte
		if wireType == protowire.BytesType {
			value, _ = protowire.ConsumeBytes(message[tagLength:])
		}
		length := tagLength + valueLength
		if err := visit(number, message[:length], value); err != nil {
			return err
		}
		message = message[length:]
	}
	return nil
}
