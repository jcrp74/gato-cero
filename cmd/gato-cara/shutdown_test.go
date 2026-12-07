//go:build windows

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTrayExitConfirmClosesCoreAndCara(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sentinel := filepath.Join(dir, shutdownSentinelName)

	// Simula a gato-core detectando y borrando shutdown.req para confirmar cierre ordenado.
	done := make(chan struct{})
	go func() {
		defer close(done)
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if _, err := os.Stat(sentinel); err == nil {
				_ = os.Remove(sentinel)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()

	caraClosed := false
	warned := ""
	ok := runTrayExit(
		func() bool { return true },
		func() error { return requestCoreShutdown(dir, 2*time.Second, 10*time.Millisecond) },
		func() { caraClosed = true },
		func(msg string) { warned = msg },
	)
	<-done

	if !ok {
		t.Fatal("expected runTrayExit to return true on confirmed exit")
	}
	if !caraClosed {
		t.Fatal("expected quitCara to be called after core confirmation")
	}
	if warned != "" {
		t.Fatalf("unexpected warning: %q", warned)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("sentinel should be removed after confirmation, err=%v", err)
	}
}

func TestTrayExitCancelClosesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sentinel := filepath.Join(dir, shutdownSentinelName)

	notifyCalled := false
	caraClosed := false
	warned := ""
	ok := runTrayExit(
		func() bool { return false },
		func() error {
			notifyCalled = true
			return requestCoreShutdown(dir, 200*time.Millisecond, 10*time.Millisecond)
		},
		func() { caraClosed = true },
		func(msg string) { warned = msg },
	)

	if ok || notifyCalled || caraClosed || warned != "" {
		t.Fatalf("cancel must not notify, close, or warn: ok=%v notify=%v cara=%v warned=%q", ok, notifyCalled, caraClosed, warned)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("cancel must not create sentinel file, err=%v", err)
	}
}

func TestTrayExitUnconfirmedCoreWarnsAndKeepsCaraOpen(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	sentinel := filepath.Join(dir, shutdownSentinelName)

	caraClosed := false
	warned := ""
	ok := runTrayExit(
		func() bool { return true },
		func() error { return requestCoreShutdown(dir, 80*time.Millisecond, 10*time.Millisecond) },
		func() { caraClosed = true },
		func(msg string) { warned = msg },
	)

	if ok {
		t.Fatal("expected runTrayExit to return false when core does not confirm")
	}
	if caraClosed {
		t.Fatal("gato-cara must remain open when core does not confirm shutdown")
	}
	if !strings.Contains(warned, "No se pudo cerrar") {
		t.Fatalf("expected visible Spanish warning, got %q", warned)
	}
	if _, err := os.Stat(sentinel); !os.IsNotExist(err) {
		t.Fatalf("stale sentinel should be cleaned up on timeout, err=%v", err)
	}
}
