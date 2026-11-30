package ipc

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"

	"gato-cero-go/internal/proto"
)

// MemoryBus es un bus IPC en memoria multiplataforma y seguro para concurrencia (-race).
// Acepta múltiples conexiones simultáneas por pipeName usando net.Pipe() y el protocolo JSONL acotado.
type MemoryBus struct {
	mu      sync.Mutex
	servers map[string]*memoryServerEntry
}

type memoryServerEntry struct {
	pipeName string
	acceptCh chan net.Conn
	stopCh   chan struct{}
	doneCh   chan struct{}
	stopOnce sync.Once
}

// NewMemoryBus crea un nuevo bus IPC en memoria listo para registrar servidores.
func NewMemoryBus() *MemoryBus {
	return &MemoryBus{
		servers: make(map[string]*memoryServerEntry),
	}
}

// StartServer registra un servidor IPC bajo pipeName y sirve conexiones concurrentes.
func (b *MemoryBus) StartServer(pipeName string, handler Handler) (Server, error) {
	entry := &memoryServerEntry{
		pipeName: pipeName,
		acceptCh: make(chan net.Conn, 64),
		stopCh:   make(chan struct{}),
		doneCh:   make(chan struct{}),
	}

	b.mu.Lock()
	if _, exists := b.servers[pipeName]; exists {
		b.mu.Unlock()
		return nil, fmt.Errorf("ipc: memory bus: server already registered for pipe %q", pipeName)
	}
	b.servers[pipeName] = entry
	b.mu.Unlock()

	go func() {
		var wg sync.WaitGroup
		defer func() {
			wg.Wait()
			close(entry.doneCh)
		}()
		for {
			select {
			case <-entry.stopCh:
				return
			case conn := <-entry.acceptCh:
				wg.Add(1)
				go func(sc net.Conn) {
					defer wg.Done()
					defer func() { _ = sc.Close() }()
					serveConnOnce(sc, handler)
				}(conn)
			}
		}
	}()

	return &memoryServer{bus: b, entry: entry}, nil
}

func serveConnOnce(conn net.Conn, handler Handler) {
	line, err := ReadBoundedLine(conn, MaxIPCLineBytes)
	if err != nil || len(line) == 0 {
		return
	}
	var resp proto.IpcResponsePayload
	req, decErr := DecodeRequestLine(line)
	if decErr != nil {
		resp = proto.IpcResponsePayload{
			Response: proto.IpcResponseError,
			Payload:  proto.ErrorPayload{Code: "INVALID_JSON", Message: decErr.Error()},
		}
	} else {
		resp = handler(req)
	}
	respLine, encErr := EncodeResponseLine(resp)
	if encErr != nil {
		return
	}
	_, _ = conn.Write(respLine)
}

// NewClient crea un cliente IPC en memoria apuntando a pipeName en este bus.
func (b *MemoryBus) NewClient(pipeName string) Client {
	return &memoryClient{bus: b, pipeName: pipeName}
}

type memoryServer struct {
	bus   *MemoryBus
	entry *memoryServerEntry
}

func (s *memoryServer) PipeName() string {
	return s.entry.pipeName
}

func (s *memoryServer) Close() error {
	s.entry.stopOnce.Do(func() {
		s.bus.mu.Lock()
		if cur, ok := s.bus.servers[s.entry.pipeName]; ok && cur == s.entry {
			delete(s.bus.servers, s.entry.pipeName)
		}
		s.bus.mu.Unlock()
		close(s.entry.stopCh)
	})
	<-s.entry.doneCh
	return nil
}

type memoryClient struct {
	bus      *MemoryBus
	pipeName string
}

func (c *memoryClient) Send(ctx context.Context, req proto.IpcRequestPayload) (proto.IpcResponsePayload, error) {
	c.bus.mu.Lock()
	entry, ok := c.bus.servers[c.pipeName]
	c.bus.mu.Unlock()
	if !ok {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: memory bus: no server registered for pipe %q", c.pipeName)
	}

	line, err := EncodeRequestLine(req)
	if err != nil {
		return proto.IpcResponsePayload{}, err
	}

	serverConn, clientConn := net.Pipe()
	defer func() { _ = clientConn.Close() }()

	select {
	case <-entry.stopCh:
		_ = serverConn.Close()
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: server %q closed", c.pipeName)
	case <-ctx.Done():
		_ = serverConn.Close()
		return proto.IpcResponsePayload{}, ctx.Err()
	case entry.acceptCh <- serverConn:
	}

	if dl, hasDL := ctx.Deadline(); hasDL {
		_ = clientConn.SetDeadline(dl)
		defer func() { _ = clientConn.SetDeadline(time.Time{}) }()
	}

	if _, err := clientConn.Write(line); err != nil {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: write request: %w", err)
	}
	respLine, err := ReadBoundedLine(clientConn, MaxIPCLineBytes)
	if err != nil {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: read response: %w", err)
	}
	return DecodeResponseLine(respLine)
}
