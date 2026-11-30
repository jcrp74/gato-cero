package ipc

import (
	"bytes"
	"context"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
)

func TestFormatSDDLForSIDAndCurrentUserSDDL(t *testing.T) {
	t.Parallel()

	sysSDDL := FormatSDDLForSID(LocalSystemSID)
	if sysSDDL != "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;IU)" {
		t.Errorf("unexpected LocalSystem SDDL: %s", sysSDDL)
	}

	userSDDL := FormatSDDLForSID("S-1-5-21-100-200-300-1001")
	wantUser := "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;IU)(A;;GA;;;S-1-5-21-100-200-300-1001)"
	if userSDDL != wantUser {
		t.Errorf("got %q, want %q", userSDDL, wantUser)
	}

	cur, err := CurrentUserSDDL()
	if err != nil {
		t.Fatalf("CurrentUserSDDL failed: %v", err)
	}
	if !strings.HasPrefix(cur, "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;IU)") {
		t.Errorf("unexpected CurrentUserSDDL prefix: %q", cur)
	}
}

func TestWireBounds256KiBRejected(t *testing.T) {
	t.Parallel()

	bigNote := strings.Repeat("A", MaxIPCLineBytes)
	req := proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSubmitUserReport,
			Payload: proto.SubmitUserReportPayload{
				Chip:  proto.UserReportChipOther,
				AppID: "indrive",
				Note:  &bigNote,
			},
		},
	}
	if _, err := EncodeRequestLine(req); err == nil {
		t.Error("expected EncodeRequestLine to reject > 256 KiB payload")
	}

	oversizedStream := bytes.NewReader(bytes.Repeat([]byte("x"), MaxIPCLineBytes+32))
	if _, err := ReadBoundedLine(oversizedStream, MaxIPCLineBytes); err == nil {
		t.Error("expected ReadBoundedLine to reject > 256 KiB line without newline")
	}
}

func TestServerAndClientConcurrentRoundTrip(t *testing.T) {
	t.Parallel()

	pipeName := fmt.Sprintf(`\\.\pipe\gato-cero-ipc-test-%d`, time.Now().UnixNano())
	var handled atomic.Int64

	srv, err := StartServer(pipeName, func(req proto.IpcRequestPayload) proto.IpcResponsePayload {
		handled.Add(1)
		switch req.RequestType {
		case proto.IpcRequestCara:
			cmd, ok := req.Payload.(proto.CaraCommandPayload)
			if !ok {
				return proto.IpcResponsePayload{Response: proto.IpcResponseError}
			}
			return proto.IpcResponsePayload{
				Response: proto.IpcResponseAck,
				Payload:  proto.AckPayload{Message: "cara:" + cmd.Action.String()},
			}
		case proto.IpcRequestNm:
			nm, ok := req.Payload.(proto.NmMessage)
			if !ok {
				return proto.IpcResponsePayload{Response: proto.IpcResponseError}
			}
			return proto.IpcResponsePayload{
				Response: proto.IpcResponseAck,
				Payload:  proto.AckPayload{Message: "nm:" + nm.ExtensionID},
			}
		default:
			return proto.IpcResponsePayload{Response: proto.IpcResponseOk}
		}
	})
	if err != nil {
		t.Fatalf("StartServer(%s): %v", pipeName, err)
	}
	defer func() { _ = srv.Close() }()

	const workers = 16
	var wg sync.WaitGroup
	errCh := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			client := NewClient(pipeName)
			note := fmt.Sprintf("reporte #%d", idx)
			var req proto.IpcRequestPayload
			var wantMsg string
			if idx%2 == 0 {
				req = proto.IpcRequestPayload{
					RequestType: proto.IpcRequestCara,
					Payload: proto.CaraCommandPayload{
						Action: proto.CaraCommandSubmitUserReport,
						Payload: proto.SubmitUserReportPayload{
							Chip:  proto.UserReportChipNoOrders,
							AppID: "alexa",
							Note:  &note,
						},
					},
				}
				wantMsg = "cara:submit_user_report"
			} else {
				extID := fmt.Sprintf("ext-%d", idx)
				req = proto.IpcRequestPayload{
					RequestType: proto.IpcRequestNm,
					Payload: proto.NmMessage{
						ExtensionID:   extID,
						ChromeProfile: "Default",
						Payload:       proto.NmPayloadPortalStoreClosed,
						PortalStoreClosed: &proto.PortalStoreClosedPayload{
							AppID:  "indrive",
							Closed: false,
						},
					},
				}
				wantMsg = "nm:" + extID
			}

			resp, sendErr := client.Send(ctx, req)
			if sendErr != nil {
				errCh <- fmt.Errorf("worker %d Send: %w", idx, sendErr)
				return
			}
			ack, ok := resp.Payload.(proto.AckPayload)
			if resp.Response != proto.IpcResponseAck || !ok || ack.Message != wantMsg {
				errCh <- fmt.Errorf("worker %d unexpected resp: %+v", idx, resp)
			}
		}(i)
	}

	wg.Wait()
	close(errCh)
	for e := range errCh {
		t.Error(e)
	}
	if handled.Load() != workers {
		t.Errorf("handled = %d, want %d", handled.Load(), workers)
	}
}
