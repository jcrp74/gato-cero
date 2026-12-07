//go:build windows

package ipc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"gato-cero-go/internal/proto"
)

const (
	pipeAccessDuplex = 0x00000003
	// fileFlagFirstPipeInstance: la PRIMERA instancia falla si otro proceso ya tiene esta tubería (7/12: un segundo gato-core,
	// relanzado por la cara o por un vigilante, sale con «failed to bind Named Pipe» en vez de correr duplicado).
	fileFlagFirstPipeInstance = 0x00080000
	pipeTypeByte              = 0x00000000
	pipeReadModeByte          = 0x00000000
	pipeWait                  = 0x00000000
	pipeRejectRemoteClients   = 0x00000008
	pipeUnlimitedInstances    = 255
	pipeBufferSize            = 65536
	sddlRevision1             = 1

	errBrokenPipe    syscall.Errno = 109
	errPipeBusy      syscall.Errno = 231
	errPipeConnected syscall.Errno = 535
)

var (
	modKernel32 = syscall.NewLazyDLL("kernel32.dll")
	modAdvapi32 = syscall.NewLazyDLL("advapi32.dll")

	procCreateNamedPipeW     = modKernel32.NewProc("CreateNamedPipeW")
	procConnectNamedPipe     = modKernel32.NewProc("ConnectNamedPipe")
	procDisconnectNamedPipe  = modKernel32.NewProc("DisconnectNamedPipe")
	procFlushFileBuffers     = modKernel32.NewProc("FlushFileBuffers")
	procWaitNamedPipeW       = modKernel32.NewProc("WaitNamedPipeW")
	procGetCurrentThread     = modKernel32.NewProc("GetCurrentThread")
	procCancelSynchronousIo  = modKernel32.NewProc("CancelSynchronousIo")
	procLocalFree            = modKernel32.NewProc("LocalFree")
	procConvertStringSDToSDW = modAdvapi32.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

type securityAttributesWin struct {
	nLength              uint32
	lpSecurityDescriptor *byte
	bInheritHandle       int32
}

// CurrentUserSDDL obtiene el SID del proceso actual en Windows y construye la DACL protegida C9.
func CurrentUserSDDL() (string, error) {
	tok, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", fmt.Errorf("ipc: open process token: %w", err)
	}
	defer func() { _ = tok.Close() }()

	tu, err := tok.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("ipc: get token user: %w", err)
	}
	sidStr, err := tu.User.Sid.String()
	if err != nil {
		return "", fmt.Errorf("ipc: format token sid: %w", err)
	}
	return FormatSDDLForSID(sidStr), nil
}

func normalizePipeName(pipeName string) string {
	if strings.HasPrefix(pipeName, `\\.\pipe\`) {
		return pipeName
	}
	clean := strings.TrimLeft(pipeName, `\/`)
	return `\\.\pipe\` + clean
}

func createSecuredPipeInstance(fullName string, sddl string, first bool) (syscall.Handle, error) {
	openMode := uintptr(pipeAccessDuplex)
	if first {
		openMode |= fileFlagFirstPipeInstance
	}
	nameUTF16, err := syscall.UTF16PtrFromString(fullName)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	sddlUTF16, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return syscall.InvalidHandle, err
	}

	var sdPtr *byte
	r1, _, convErr := procConvertStringSDToSDW.Call(
		uintptr(unsafe.Pointer(sddlUTF16)), //nolint:gosec // G103: puntero UTF-16 local mantenido vivo
		sddlRevision1,
		uintptr(unsafe.Pointer(&sdPtr)), //nolint:gosec // G103: puntero de salida Win32 liberado con LocalFree
		0,
	)
	runtime.KeepAlive(sddlUTF16)
	if r1 == 0 || sdPtr == nil {
		return syscall.InvalidHandle, fmt.Errorf("ipc: ConvertStringSecurityDescriptor: %w", convErr)
	}
	defer func() {
		_, _, _ = procLocalFree.Call(uintptr(unsafe.Pointer(sdPtr))) //nolint:gosec // G103: liberación Win32 LocalFree
	}()

	sa := securityAttributesWin{
		nLength:              uint32(unsafe.Sizeof(securityAttributesWin{})), //nolint:gosec // G103,G115: tamaño constante
		lpSecurityDescriptor: sdPtr,
		bInheritHandle:       0,
	}

	h, _, pipeErr := procCreateNamedPipeW.Call(
		uintptr(unsafe.Pointer(nameUTF16)), //nolint:gosec // G103: puntero UTF-16 local mantenido vivo
		openMode,
		pipeTypeByte|pipeReadModeByte|pipeWait|pipeRejectRemoteClients,
		pipeUnlimitedInstances,
		pipeBufferSize,
		pipeBufferSize,
		2000,
		uintptr(unsafe.Pointer(&sa)), //nolint:gosec // G103: SECURITY_ATTRIBUTES local mantenido vivo
	)
	runtime.KeepAlive(nameUTF16)
	runtime.KeepAlive(&sa)

	handle := syscall.Handle(h)
	if handle == syscall.InvalidHandle {
		return syscall.InvalidHandle, fmt.Errorf("ipc: CreateNamedPipeW %s: %w", fullName, pipeErr)
	}
	return handle, nil
}

type winPipeServer struct {
	pipeName     string
	fullName     string
	stopped      atomic.Bool
	acceptThread atomic.Uintptr
	doneCh       chan struct{}
	stopOnce     sync.Once
}

func (s *winPipeServer) PipeName() string {
	return s.pipeName
}

func (s *winPipeServer) Close() error {
	s.stopOnce.Do(func() {
		s.stopped.Store(true)
		pokePipe(s.fullName)
		if th := s.acceptThread.Load(); th != 0 {
			_, _, _ = procCancelSynchronousIo.Call(th)
			_ = syscall.CloseHandle(syscall.Handle(th))
		}
	})
	<-s.doneCh
	return nil
}

func pokePipe(fullName string) {
	nameUTF16, err := syscall.UTF16PtrFromString(fullName)
	if err != nil {
		return
	}
	h, createErr := syscall.CreateFile(
		nameUTF16,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil,
		syscall.OPEN_EXISTING,
		0,
		0,
	)
	if createErr == nil && h != syscall.InvalidHandle {
		_ = syscall.CloseHandle(h)
	}
}

// StartServer inicia un servidor IPC sobre Windows Named Pipe con DACL C9 del usuario actual.
func StartServer(pipeName string, handler Handler) (Server, error) {
	fullName := normalizePipeName(pipeName)
	sddl, err := CurrentUserSDDL()
	if err != nil {
		return nil, err
	}

	firstPipe, err := createSecuredPipeInstance(fullName, sddl, true)
	if err != nil {
		return nil, err
	}

	srv := &winPipeServer{
		pipeName: pipeName,
		fullName: fullName,
		doneCh:   make(chan struct{}),
	}

	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		curProc, procErr := syscall.GetCurrentProcess()
		if procErr == nil {
			pseudoThread, _, _ := procGetCurrentThread.Call()
			var realThread syscall.Handle
			if dupErr := syscall.DuplicateHandle(curProc, syscall.Handle(pseudoThread), curProc, &realThread, 0, false, syscall.DUPLICATE_SAME_ACCESS); dupErr == nil {
				srv.acceptThread.Store(uintptr(realThread))
			}
		}

		var wg sync.WaitGroup
		defer func() {
			wg.Wait()
			close(srv.doneCh)
		}()

		cur := firstPipe
		hasCur := true

		for {
			if srv.stopped.Load() {
				if hasCur {
					_ = syscall.CloseHandle(cur)
				}
				return
			}

			if !hasCur {
				next, createErr := createSecuredPipeInstance(fullName, sddl, false)
				if createErr != nil {
					if srv.stopped.Load() {
						return
					}
					continue
				}
				cur = next
			}

			r1, _, connErr := procConnectNamedPipe.Call(uintptr(cur), 0)
			connected := r1 != 0 || errors.Is(connErr, errPipeConnected)

			if srv.stopped.Load() {
				_, _, _ = procDisconnectNamedPipe.Call(uintptr(cur))
				_ = syscall.CloseHandle(cur)
				return
			}

			if !connected {
				_ = syscall.CloseHandle(cur)
				hasCur = false
				continue
			}

			accepted := cur
			if next, nextErr := createSecuredPipeInstance(fullName, sddl, false); nextErr == nil {
				cur = next
				hasCur = true
			} else {
				hasCur = false
			}

			wg.Add(1)
			go func(h syscall.Handle) {
				defer wg.Done()
				serveWinPipeHandle(h, handler)
			}(accepted)
		}
	}()

	return srv, nil
}

type handleReadWriter struct {
	h syscall.Handle
}

func (rw handleReadWriter) Read(p []byte) (int, error) {
	var n uint32
	err := syscall.ReadFile(rw.h, p, &n, nil)
	if err != nil {
		if errors.Is(err, errBrokenPipe) {
			return 0, io.EOF
		}
		return 0, err
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}

func (rw handleReadWriter) Write(p []byte) (int, error) {
	total := 0
	for len(p) > 0 {
		var written uint32
		if err := syscall.WriteFile(rw.h, p, &written, nil); err != nil {
			return total, err
		}
		if written == 0 {
			return total, io.ErrShortWrite
		}
		total += int(written)
		p = p[written:]
	}
	return total, nil
}

func serveWinPipeHandle(h syscall.Handle, handler Handler) {
	defer func() {
		_, _, _ = procDisconnectNamedPipe.Call(uintptr(h))
		_ = syscall.CloseHandle(h)
	}()

	rw := handleReadWriter{h: h}
	line, err := ReadBoundedLine(rw, MaxIPCLineBytes)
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
	if _, wErr := rw.Write(respLine); wErr == nil {
		_, _, _ = procFlushFileBuffers.Call(uintptr(h))
	}
}

type winPipeClient struct {
	fullName string
}

// NewClient crea un cliente IPC sobre Windows Named Pipe apuntando a pipeName.
func NewClient(pipeName string) Client {
	return &winPipeClient{fullName: normalizePipeName(pipeName)}
}

func (c *winPipeClient) Send(ctx context.Context, req proto.IpcRequestPayload) (proto.IpcResponsePayload, error) {
	line, err := EncodeRequestLine(req)
	if err != nil {
		return proto.IpcResponsePayload{}, err
	}

	h, err := c.openClientHandle(ctx)
	if err != nil {
		return proto.IpcResponsePayload{}, err
	}
	defer func() { _ = syscall.CloseHandle(h) }()

	rw := handleReadWriter{h: h}
	if _, err := rw.Write(line); err != nil {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: write named pipe: %w", err)
	}
	_, _, _ = procFlushFileBuffers.Call(uintptr(h))

	respLine, err := ReadBoundedLine(rw, MaxIPCLineBytes)
	if err != nil {
		return proto.IpcResponsePayload{}, fmt.Errorf("ipc: read named pipe: %w", err)
	}
	return DecodeResponseLine(respLine)
}

func (c *winPipeClient) openClientHandle(ctx context.Context) (syscall.Handle, error) {
	nameUTF16, err := syscall.UTF16PtrFromString(c.fullName)
	if err != nil {
		return syscall.InvalidHandle, err
	}

	for attempt := 0; attempt < 16; attempt++ {
		if err := ctx.Err(); err != nil {
			return syscall.InvalidHandle, err
		}
		h, createErr := syscall.CreateFile(
			nameUTF16,
			syscall.GENERIC_READ|syscall.GENERIC_WRITE,
			0,
			nil,
			syscall.OPEN_EXISTING,
			0,
			0,
		)
		if createErr == nil && h != syscall.InvalidHandle {
			return h, nil
		}
		if errors.Is(createErr, errPipeBusy) {
			waitMs := uint32(250)
			if dl, ok := ctx.Deadline(); ok {
				rem := time.Until(dl).Milliseconds()
				if rem <= 0 {
					return syscall.InvalidHandle, context.DeadlineExceeded
				}
				if rem < 250 {
					waitMs = uint32(rem) //nolint:gosec // acotado a 1..249
				}
			}
			_, _, _ = procWaitNamedPipeW.Call(
				uintptr(unsafe.Pointer(nameUTF16)), //nolint:gosec // G103: puntero UTF-16 local mantenido vivo
				uintptr(waitMs),
			)
			runtime.KeepAlive(nameUTF16)
			continue
		}
		return syscall.InvalidHandle, fmt.Errorf("ipc: open pipe %s: %w", c.fullName, createErr)
	}
	return syscall.InvalidHandle, fmt.Errorf("ipc: pipe %s busy after retries", c.fullName)
}
