//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"go.uber.org/goleak"

	"odea/server/internal/ports"
)

const (
	eventModifyState = 0x0002
	seKernelObject   = 6
	daclSecurityInfo = 0x00000004
)

var (
	procOpenEventW                        = kernel32DLL.NewProc("OpenEventW")
	procGetSecurityInfo                   = advapi32DLL.NewProc("GetSecurityInfo")
	procConvertSecurityDescriptorToString = advapi32DLL.NewProc("ConvertSecurityDescriptorToStringSecurityDescriptorW")
)

func signalNamedStopEvent(eventName string) error {
	namePtr, err := syscall.UTF16PtrFromString(eventName)
	if err != nil {
		return err
	}
	handle, _, callErr := procOpenEventW.Call(eventModifyState, 0, uintptr(unsafe.Pointer(namePtr)))
	if handle == 0 {
		return fmt.Errorf("open event %q: %w", eventName, callErr)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	res, _, callErr := procSetEvent.Call(handle)
	if res == 0 {
		return fmt.Errorf("set event %q: %w", eventName, callErr)
	}
	return nil
}

func formatSecurityDescriptorDACLSDDL(secDesc uintptr) (string, error) {
	var strPtr *uint16
	var strLen uint32
	res, _, callErr := procConvertSecurityDescriptorToString.Call(
		secDesc,
		sddlRevision1,
		daclSecurityInfo,
		uintptr(unsafe.Pointer(&strPtr)),
		uintptr(unsafe.Pointer(&strLen)),
	)
	if res == 0 {
		return "", fmt.Errorf("ConvertSecurityDescriptorToStringSecurityDescriptorW: %w", callErr)
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(uintptr(unsafe.Pointer(strPtr)))) }()

	return syscall.UTF16ToString(unsafe.Slice(strPtr, strLen)), nil
}

func canonicalizeSDDL(sddl string) (string, error) {
	sddlPtr, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return "", fmt.Errorf("encode sddl: %w", err)
	}
	var secDesc uintptr
	res, _, callErr := procConvertStringSecurityDescriptor.Call(
		uintptr(unsafe.Pointer(sddlPtr)),
		sddlRevision1,
		uintptr(unsafe.Pointer(&secDesc)),
		0,
	)
	if res == 0 {
		return "", fmt.Errorf("ConvertStringSecurityDescriptorToSecurityDescriptorW: %w", callErr)
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(secDesc)) }()

	return formatSecurityDescriptorDACLSDDL(secDesc)
}

func readEventDACLSDDL(handle syscall.Handle) (string, error) {
	var secDesc uintptr
	status, _, _ := procGetSecurityInfo.Call(
		uintptr(handle),
		seKernelObject,
		daclSecurityInfo,
		0,
		0,
		0,
		0,
		uintptr(unsafe.Pointer(&secDesc)),
	)
	if status != 0 {
		return "", fmt.Errorf("GetSecurityInfo status=%d", status)
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(secDesc)) }()

	return formatSecurityDescriptorDACLSDDL(secDesc)
}

func runPlatformGracefulShutdownTests(t *testing.T) {
	t.Run("named event triggers graceful shutdown", testWindowsNamedEventTriggersGracefulShutdown)
	t.Run("stop event has owner-only protected DACL", testWindowsStopEventHasOwnerOnlyProtectedDACL)
	t.Run("create owner-only event refuses preexisting event", testWindowsCreateOwnerOnlyEventRefusesPreexistingEvent)
}

func testWindowsNamedEventTriggersGracefulShutdown(t *testing.T) {
	defer goleak.VerifyNone(t)

	eventName := fmt.Sprintf("%s%d-graceful", windowsStopEventPrefix, os.Getpid())
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	ctx, stop := notifyShutdownContextForEvent(context.Background(), eventName, logger)
	defer stop()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := listener.Addr().String()
	clk := ports.NewFakeClock(time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC))

	done := make(chan error, 1)
	go func() {
		done <- run(ctx, config{
			Mode:            modeAll,
			ListenAddr:      addr,
			ShutdownTimeout: 5 * time.Second,
		}, clk, logger, listener)
	}()

	transport := &http.Transport{}
	client := &http.Client{Timeout: 2 * time.Second, Transport: transport}
	resp, err := client.Get("http://" + addr + "/api/v3/health")
	if err != nil {
		stop()
		t.Fatalf("GET /api/v3/health: %v", err)
	}
	_ = resp.Body.Close()
	transport.CloseIdleConnections()
	if resp.StatusCode != http.StatusOK {
		stop()
		t.Fatalf("GET /api/v3/health status = %d, want 200", resp.StatusCode)
	}

	if err := signalNamedStopEvent(eventName); err != nil {
		stop()
		t.Fatalf("signalNamedStopEvent: %v", err)
	}

	select {
	case runErr := <-done:
		if runErr != nil {
			t.Fatalf("run returned error on Windows event shutdown: %v", runErr)
		}
	case <-time.After(5 * time.Second):
		stop()
		t.Fatal("server did not shut down within timeout after named event signal")
	}

	stop()
}

func testWindowsStopEventHasOwnerOnlyProtectedDACL(t *testing.T) {
	defer goleak.VerifyNone(t)

	sidText, err := currentProcessUserSID()
	if err != nil {
		t.Fatalf("currentProcessUserSID: %v", err)
	}
	rawExpected, err := buildOwnerOnlySDDL()
	if err != nil {
		t.Fatalf("buildOwnerOnlySDDL: %v", err)
	}
	wantRaw := "D:P(A;;0x001f0003;;;" + sidText + ")"
	if rawExpected != wantRaw {
		t.Fatalf("buildOwnerOnlySDDL() = %q, want %q", rawExpected, wantRaw)
	}
	canonicalExpected, err := canonicalizeSDDL(rawExpected)
	if err != nil {
		t.Fatalf("canonicalizeSDDL: %v", err)
	}

	eventName := fmt.Sprintf("%s%d-acl", windowsStopEventPrefix, os.Getpid())
	handle, err := createOwnerOnlyEvent(eventName)
	if err != nil {
		t.Fatalf("createOwnerOnlyEvent: %v", err)
	}
	defer func() { _ = syscall.CloseHandle(handle) }()

	actualSDDL, err := readEventDACLSDDL(handle)
	if err != nil {
		t.Fatalf("readEventDACLSDDL: %v", err)
	}
	if !strings.HasPrefix(actualSDDL, "D:P") {
		t.Fatalf("expected protected DACL (D:P...), got %q", actualSDDL)
	}
	if strings.Count(actualSDDL, "(") != 1 {
		t.Fatalf("expected exactly one ACE for current user, got %q", actualSDDL)
	}
	if actualSDDL != canonicalExpected {
		t.Fatalf("event DACL %q != canonical owner-only DACL %q (raw %q)", actualSDDL, canonicalExpected, rawExpected)
	}
}

func testWindowsCreateOwnerOnlyEventRefusesPreexistingEvent(t *testing.T) {
	defer goleak.VerifyNone(t)

	eventName := fmt.Sprintf("%s%d-preexisting", windowsStopEventPrefix, os.Getpid())
	namePtr, err := syscall.UTF16PtrFromString(eventName)
	if err != nil {
		t.Fatalf("UTF16PtrFromString: %v", err)
	}
	preexisting, _, callErr := procCreateEventW.Call(0, 1, 0, uintptr(unsafe.Pointer(namePtr)))
	if preexisting == 0 {
		t.Fatalf("create preexisting event: %v", callErr)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(preexisting)) }()

	handle, err := createOwnerOnlyEvent(eventName)
	if err == nil {
		_ = syscall.CloseHandle(handle)
		t.Fatal("createOwnerOnlyEvent must refuse preexisting event")
	}
	if !errors.Is(err, windowsErrorAlreadyExists) {
		t.Fatalf("createOwnerOnlyEvent error = %v, want %v", err, windowsErrorAlreadyExists)
	}
}
