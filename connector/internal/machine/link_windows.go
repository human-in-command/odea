//go:build windows

package machine

// No link on Windows: the bin folder is added to the user's Path without administrator rights, then broadcast (WM_SETTINGCHANGE).
// Terminals already open keep the Path they started with.

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"odea/connector/internal/contract"
)

func (machineWindows) PointerPath() contract.Pointer { return windowsLink{} }

type windowsLink struct{}

const environmentKey = `Environment`

func (windowsLink) Location() string { return `User Path, HKCU\Environment` }

// The type is kept when the value is written back (REG_SZ or REG_EXPAND_SZ); a missing value reads as empty REG_EXPAND_SZ.
func readPath() (string, uint32, error) {
	k, err := registry.OpenKey(registry.CURRENT_USER, environmentKey, registry.QUERY_VALUE)
	if err != nil {
		return "", 0, err
	}
	defer k.Close()
	v, typ, err := k.GetStringValue("Path")
	if errors.Is(err, registry.ErrNotExist) {
		return "", registry.EXPAND_SZ, nil
	}
	return v, typ, err
}

func writePath(value string, typ uint32) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, environmentKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if typ == registry.SZ && !strings.Contains(value, "%") {
		return k.SetStringValue("Path", value)
	}
	return k.SetExpandStringValue("Path", value)
}

var (
	user32                 = windows.NewLazySystemDLL("user32.dll")
	procSendMessageTimeout = user32.NewProc("SendMessageTimeoutW")
)

// WM_SETTINGCHANGE to all windows, with SMTO_ABORTIFHUNG and 5 s at most per window: a hung window must not block it.
func broadcast() {
	const hwndBroadcast, wmSettingChange, smtoAbortIfHung = 0xFFFF, 0x001A, 0x0002
	name, err := windows.UTF16PtrFromString("Environment")
	if err != nil || procSendMessageTimeout.Find() != nil {
		return
	}
	var result uintptr
	_, _, _ = procSendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(name)),
		smtoAbortIfHung, 5000, uintptr(unsafe.Pointer(&result)))
}

func (windowsLink) Install(binary string) (string, error) {
	folder := filepath.Dir(binary)
	value, typ, err := readPath()
	if err != nil {
		return "", fmt.Errorf(`unreadable user Path (HKCU\Environment): %v`, err)
	}
	fresh, change := AddToPath(value, folder, PersonalFolder())
	if !change {
		return fmt.Sprintf("link: %s already in user Path", folder), nil
	}
	if err := writePath(fresh, typ); err != nil {
		return "", fmt.Errorf(`User Path not writable (HKCU\Environment): %v`, err)
	}
	broadcast()
	return fmt.Sprintf("link: %s added to user Path (for terminals opened after install)", folder), nil
}

func (windowsLink) Remove(binary string) (string, error) {
	folder := filepath.Dir(binary)
	value, typ, err := readPath()
	if err != nil {
		return "", fmt.Errorf(`unreadable user Path (HKCU\Environment): %v`, err)
	}
	fresh, change := RemoveFromPath(value, folder, PersonalFolder())
	if !change {
		return "link: " + folder + " not in user Path, nothing to remove", nil
	}
	if err := writePath(fresh, typ); err != nil {
		return "", fmt.Errorf(`User Path not writable (HKCU\Environment): %v`, err)
	}
	broadcast()
	return "link: " + folder + " removed from user Path", nil
}

func (windowsLink) Verify(binary string) string {
	folder := filepath.Dir(binary)
	value, _, err := readPath()
	if err != nil {
		return `unreadable user Path (HKCU\Environment)`
	}
	if !EntryPresent(value, folder, PersonalFolder()) {
		return folder + ` missing from user Path (HKCU\Environment)`
	}
	return ""
}
