//go:build windows

package ipc

import (
	"fmt"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
)

// 7/12 (T-gato-autoreparacion): un segundo gato-core (relanzado por la cara o por un vigilante) no puede abrir la misma
// tubería mientras el primero la tiene; al cerrarse el primero, sí.
func TestSecondServerOnSamePipeFailsUntilFirstCloses(t *testing.T) {
	t.Parallel()
	name := fmt.Sprintf(`\.\pipe\gato-cero-ipc-first-%d`, time.Now().UnixNano())
	h := func(proto.IpcRequestPayload) proto.IpcResponsePayload {
		return proto.IpcResponsePayload{Response: proto.IpcResponseOk}
	}
	a, err := StartServer(name, h)
	if err != nil {
		t.Fatalf("primer servidor: %v", err)
	}
	if b, err := StartServer(name, h); err == nil {
		_ = b.Close()
		_ = a.Close()
		t.Fatal("el segundo servidor con la misma tubería debía fallar")
	}
	_ = a.Close()
	c, err := StartServer(name, h)
	if err != nil {
		t.Fatalf("tras cerrar el primero, un servidor nuevo debía abrir: %v", err)
	}
	_ = c.Close()
}
