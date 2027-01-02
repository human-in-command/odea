//go:build windows

package localserver

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"

	"odea/connector/internal/machine"
)

const (
	WindowsServerStopEventPrefix     = `Local\odea-server-stop-`
	WindowsSupervisorStopEventPrefix = `Local\odea-server-supervisor-stop-`
	windowsEventModifyState          = 0x0002
	windowsSDDLRevision1             = 1
	windowsInfiniteTimeout           = 0xFFFFFFFF
	windowsWaitObject0               = 0
	windowsErrorAlreadyExists        = syscall.Errno(183)
	windowsErrorFileNotFound         = syscall.Errno(2)
)

var (
	kernel32DLL                         = syscall.NewLazyDLL("kernel32.dll")
	advapi32DLL                         = syscall.NewLazyDLL("advapi32.dll")
	procCreateEventW                    = kernel32DLL.NewProc("CreateEventW")
	procOpenEventW                      = kernel32DLL.NewProc("OpenEventW")
	procSetEvent                        = kernel32DLL.NewProc("SetEvent")
	procWaitForMultipleObjects          = kernel32DLL.NewProc("WaitForMultipleObjects")
	procConvertStringSecurityDescriptor = advapi32DLL.NewProc("ConvertStringSecurityDescriptorToSecurityDescriptorW")
)

func windowsServerStopEventName(pid int) string {
	return fmt.Sprintf("%s%d", WindowsServerStopEventPrefix, pid)
}

func windowsSupervisorStopEventName(pid int) string {
	return fmt.Sprintf("%s%d", WindowsSupervisorStopEventPrefix, pid)
}

func signalNamedWindowsEvent(eventName string) error {
	namePtr, err := syscall.UTF16PtrFromString(eventName)
	if err != nil {
		return err
	}
	handle, _, callErr := procOpenEventW.Call(windowsEventModifyState, 0, uintptr(unsafe.Pointer(namePtr)))
	if handle == 0 {
		if errors.Is(callErr, windowsErrorFileNotFound) {
			return nil
		}
		return fmt.Errorf("open event %q: %w", eventName, callErr)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()

	res, _, callErr := procSetEvent.Call(handle)
	if res == 0 {
		return fmt.Errorf("set event %q: %w", eventName, callErr)
	}
	return nil
}

func signalServerGracefulStop(pid int) error {
	if pid <= 1 {
		return nil
	}
	return signalNamedWindowsEvent(windowsServerStopEventName(pid))
}

func signalSupervisorGracefulStop(pid int) error {
	if pid <= 1 {
		return nil
	}
	return signalNamedWindowsEvent(windowsSupervisorStopEventName(pid))
}

func forceKillProcess(pid int) error {
	if pid <= 1 {
		return nil
	}
	handle, err := windows.OpenProcess(windows.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		if errors.Is(err, windows.ERROR_INVALID_PARAMETER) {
			return nil
		}
		return err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	return windows.TerminateProcess(handle, 1)
}

func ownedByAnotherUser(pid int) bool {
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	_ = windows.CloseHandle(handle)
	return false
}

func notifySupervisorStopContext(parent context.Context) (context.Context, func()) {
	sigCtx, sigStop := signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
	stopEvent, err := createSupervisorOwnerOnlyEvent(windowsSupervisorStopEventName(os.Getpid()))
	if err != nil {
		return sigCtx, sigStop
	}
	doneEvent, err := createAnonymousWindowsEvent()
	if err != nil {
		_ = syscall.CloseHandle(stopEvent)
		return sigCtx, sigStop
	}
	ctx, cancel := context.WithCancel(sigCtx)
	waiterDone := make(chan struct{})
	go waitForWindowsStopEvent(stopEvent, doneEvent, cancel, waiterDone)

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

func waitForWindowsStopEvent(stopEvent, doneEvent syscall.Handle, cancel context.CancelFunc, waiterDone chan struct{}) {
	defer close(waiterDone)
	handles := [2]syscall.Handle{stopEvent, doneEvent}
	ret, _, _ := procWaitForMultipleObjects.Call(
		uintptr(len(handles)),
		uintptr(unsafe.Pointer(&handles[0])),
		0,
		windowsInfiniteTimeout,
	)
	if ret == windowsWaitObject0 {
		cancel()
	}
}

func createSupervisorOwnerOnlyEvent(eventName string) (syscall.Handle, error) {
	sidText, err := machine.CurrentSID()
	if err != nil {
		return 0, err
	}
	sddlPtr, err := syscall.UTF16PtrFromString("D:P(A;;0x001f0003;;;" + sidText + ")")
	if err != nil {
		return 0, err
	}
	var secDesc uintptr
	res, _, callErr := procConvertStringSecurityDescriptor.Call(
		uintptr(unsafe.Pointer(sddlPtr)),
		windowsSDDLRevision1,
		uintptr(unsafe.Pointer(&secDesc)),
		0,
	)
	if res == 0 {
		return 0, fmt.Errorf("convert security descriptor: %w", callErr)
	}
	defer func() { _, _ = syscall.LocalFree(syscall.Handle(secDesc)) }()

	namePtr, err := syscall.UTF16PtrFromString(eventName)
	if err != nil {
		return 0, err
	}
	attrs := syscall.SecurityAttributes{
		Length:             uint32(unsafe.Sizeof(syscall.SecurityAttributes{})),
		SecurityDescriptor: secDesc,
		InheritHandle:      0,
	}
	handle, _, callErr := procCreateEventW.Call(uintptr(unsafe.Pointer(&attrs)), 1, 0, uintptr(unsafe.Pointer(namePtr)))
	if handle == 0 {
		return 0, fmt.Errorf("create event %q: %w", eventName, callErr)
	}
	if errors.Is(callErr, windowsErrorAlreadyExists) {
		_ = syscall.CloseHandle(syscall.Handle(handle))
		return 0, fmt.Errorf("event %q already exists: %w", eventName, callErr)
	}
	return syscall.Handle(handle), nil
}

func createAnonymousWindowsEvent() (syscall.Handle, error) {
	handle, _, callErr := procCreateEventW.Call(0, 1, 0, 0)
	if handle == 0 {
		return 0, fmt.Errorf("create anonymous event: %w", callErr)
	}
	return syscall.Handle(handle), nil
}
