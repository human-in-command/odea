//go:build windows

package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"unsafe"
)

const (
	windowsStopEventPrefix    = `Local\odea-server-stop-`
	sddlRevision1             = 1
	windowsInfiniteTimeout    = 0xFFFFFFFF
	waitObject0               = 0
	windowsErrorAlreadyExists = syscall.Errno(183)
)

var (
	kernel32DLL                         = syscall.NewLazyDLL("kernel32.dll")
	advapi32DLL                         = syscall.NewLazyDLL("advapi32.dll")
	procCreateEventW                    = kernel32DLL.NewProc("CreateEventW")
	procSetEvent                        = kernel32DLL.NewProc("SetEvent")
	procWaitForMultipleObjects          = kernel32DLL.NewProc("WaitForMultipleObjects")
	procConvertStringSecurityDescriptor = advapi32DLL.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

func windowsStopEventName(pid int) string {
	return fmt.Sprintf("%s%d", windowsStopEventPrefix, pid)
}

func notifyShutdownContext(parent context.Context, logger *slog.Logger) (context.Context, func()) {
	return notifyShutdownContextForEvent(parent, windowsStopEventName(os.Getpid()), logger)
}

func notifyShutdownContextForEvent(parent context.Context, eventName string, logger *slog.Logger) (context.Context, func()) {
	sigCtx, sigStop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)

	stopEvent, err := createOwnerOnlyEvent(eventName)
	if err != nil {
		if logger != nil {
			logger.Warn("windows named shutdown event unavailable; console signals only", slog.String("error", err.Error()))
		}
		return sigCtx, sigStop
	}

	doneEvent, err := createAnonymousEvent()
	if err != nil {
		_ = syscall.CloseHandle(stopEvent)
		if logger != nil {
			logger.Warn("windows shutdown wake event unavailable; console signals only", slog.String("error", err.Error()))
		}
		return sigCtx, sigStop
	}

	ctx, cancel := context.WithCancel(sigCtx)
	waiterDone := make(chan struct{})
	go waitForStopEvent(stopEvent, doneEvent, cancel, waiterDone)

	var once sync.Once
	cleanup := func() {
		once.Do(func() {
			sigStop()
			cancel()
			_, _, _ = procSetEvent.Call(uintptr(doneEvent))
			<-waiterDone
			_ = syscall.CloseHandle(stopEvent)
			_ = syscall.CloseHandle(doneEvent)
		})
	}
	return ctx, cleanup
}

func waitForStopEvent(stopEvent, doneEvent syscall.Handle, cancel context.CancelFunc, waiterDone chan struct{}) {
	defer close(waiterDone)
	handles := [2]syscall.Handle{stopEvent, doneEvent}
	ret, _, _ := procWaitForMultipleObjects.Call(
		uintptr(len(handles)),
		uintptr(unsafe.Pointer(&handles[0])),
		0,
		windowsInfiniteTimeout,
	)
	if ret == waitObject0 {
		cancel()
	}
}

func currentProcessUserSID() (string, error) {
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		return "", fmt.Errorf("open current process token: %w", err)
	}
	defer func() { _ = token.Close() }()

	tokenUser, err := token.GetTokenUser()
	if err != nil {
		return "", fmt.Errorf("get token user: %w", err)
	}
	sidText, err := tokenUser.User.Sid.String()
	if err != nil {
		return "", fmt.Errorf("format user sid: %w", err)
	}
	return sidText, nil
}

func buildOwnerOnlySDDL() (string, error) {
	sidText, err := currentProcessUserSID()
	if err != nil {
		return "", err
	}
	return "D:P(A;;0x001f0003;;;" + sidText + ")", nil
}

func createOwnerOnlyEvent(eventName string) (syscall.Handle, error) {
	sddl, err := buildOwnerOnlySDDL()
	if err != nil {
		return 0, err
	}
	sddlPtr, err := syscall.UTF16PtrFromString(sddl)
	if err != nil {
		return 0, fmt.Errorf("encode sddl: %w", err)
	}
	var secDesc uintptr
	res, _, callErr := procConvertStringSecurityDescriptor.Call(
		uintptr(unsafe.Pointer(sddlPtr)),
		sddlRevision1,
		uintptr(unsafe.Pointer(&secDesc)),
		0,
	)
	if res == 0 {
		return 0, fmt.Errorf("convert security descriptor: %w", callErr)
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(secDesc)) }()

	namePtr, err := syscall.UTF16PtrFromString(eventName)
	if err != nil {
		return 0, fmt.Errorf("encode event name: %w", err)
	}
	attrs := syscall.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		SecurityDescriptor: secDesc,
		InheritHandle:      0,
	}
	handle, _, callErr := procCreateEventW.Call(
		uintptr(unsafe.Pointer(&attrs)),
		1,
		0,
		uintptr(unsafe.Pointer(namePtr)),
	)
	if handle == 0 {
		return 0, fmt.Errorf("create event %q: %w", eventName, callErr)
	}
	if errors.Is(callErr, windowsErrorAlreadyExists) {
		_ = syscall.CloseHandle(syscall.Handle(handle))
		return 0, fmt.Errorf("stop event %q already exists: %w", eventName, callErr)
	}
	return syscall.Handle(handle), nil
}

func createAnonymousEvent() (syscall.Handle, error) {
	handle, _, callErr := procCreateEventW.Call(0, 1, 0, 0)
	if handle == 0 {
		return 0, fmt.Errorf("create anonymous event: %w", callErr)
	}
	return syscall.Handle(handle), nil
}
