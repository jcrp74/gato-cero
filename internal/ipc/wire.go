package ipc

import (
	"encoding/json"
	"fmt"
	"io"

	"gato-cero-go/internal/proto"
)

// EncodeRequestLine serializa una solicitud IPC a una línea JSON terminada en '\n'.
func EncodeRequestLine(req proto.IpcRequestPayload) ([]byte, error) {
	data, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("ipc: encode request: %w", err)
	}
	line := make([]byte, 0, len(data)+1)
	line = append(line, data...)
	line = append(line, '\n')
	if len(line) > MaxIPCLineBytes {
		return nil, fmt.Errorf("ipc: request line exceeds max size %d bytes (got %d)", MaxIPCLineBytes, len(line))
	}
	return line, nil
}

// DecodeRequestLine deserializa una línea JSON a una solicitud IPC.
func DecodeRequestLine(line []byte) (proto.IpcRequestPayload, error) {
	if len(line) > MaxIPCLineBytes {
		return proto.IpcRequestPayload{}, fmt.Errorf("ipc: request line exceeds max size %d bytes (got %d)", MaxIPCLineBytes, len(line))
	}
	if len(line) > 0 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	var req proto.IpcRequestPayload
	if err := json.Unmarshal(line, &req); err != nil {
		return proto.IpcRequestPayload{}, fmt.Errorf("ipc: decode request: %w", err)
	}
	return req, nil
}

// EncodeResponseLine serializa una respuesta IPC a una línea JSON terminada en '\n'.
func EncodeResponseLine(resp proto.IpcResponsePayload) ([]byte, error) {
	data, err := json.Marshal(resp)
	if err != nil {
		return nil, fmt.Errorf("ipc: encode response: %w", err)
	}
	line := make([]byte, 0, len(data)+1)
	line = append(line, data...)
	line = append(line, '\n')
	if len(line) > MaxIPCLineBytes {
		return nil, fmt.Errorf("ipc: response line exceeds max size %d bytes (got %d)", MaxIPCLineBytes, len(line))
	}
	return line, nil
}

// DecodeResponseLine deserializa una línea JSON a una respuesta IPC.
func DecodeResponseLine(line []byte) (proto.IpcResponsePayload, error) {
	if len(line) > MaxIPCLineBytes {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: response line exceeds max size %d bytes (got %d)", MaxIPCLineBytes, len(line))
	}
	if len(line) > 0 && line[len(line)-1] == '\n' {
		line = line[:len(line)-1]
	}
	var resp proto.IpcResponsePayload
	if err := json.Unmarshal(line, &resp); err != nil {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: decode response: %w", err)
	}
	return resp, nil
}

// ReadBoundedLine lee de r hasta encontrar '\n' o EOF, sin acumular jamás más de
// maxBytes en RAM (invariante C2). Devuelve la línea sin el '\n' final.
func ReadBoundedLine(r io.Reader, maxBytes int) ([]byte, error) {
	if maxBytes <= 0 {
		return nil, fmt.Errorf("ipc: maxBytes must be positive, got %d", maxBytes)
	}
	buf := make([]byte, 0, 256)
	one := make([]byte, 1)
	for {
		n, err := r.Read(one)
		if n > 0 {
			if one[0] == '\n' {
				return buf, nil
			}
			if len(buf) >= maxBytes {
				return nil, fmt.Errorf("ipc: line exceeds max size %d bytes", maxBytes)
			}
			buf = append(buf, one[0])
		}
		if err == io.EOF {
			return buf, nil
		}
		if err != nil {
			return nil, fmt.Errorf("ipc: read line: %w", err)
		}
	}
}
