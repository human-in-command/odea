package machine

import (
	"encoding/csv"
	"fmt"
	"strings"
	"unicode/utf16"
)

// WindowsName: "Windows 11 (build 22631)"; Windows 11 keeps version number
// 10.0, only the build tells it apart (22000 and later).
func WindowsName(major, minor, build uint32) string {
	switch {
	case major == 10 && minor == 0 && build >= 22000:
		return fmt.Sprintf("Windows 11 (build %d)", build)
	case major == 10 && minor == 0:
		return fmt.Sprintf("Windows 10 (build %d)", build)
	default:
		return fmt.Sprintf("Windows %d.%d (build %d)", major, minor, build)
	}
}

func MachineArch(m uint16) string {
	switch m {
	case 0x8664:
		return "amd64"
	case 0xAA64:
		return "arm64"
	case 0x014c:
		return "386"
	case 0x01c4:
		return "arm"
	}
	return ""
}

// PlausibleParent: a parent born after the child is a reused PID (FILETIME
// creation times; equal: plausible).
func PlausibleParent(parentStart, childStart uint64) bool { return parentStart <= childStart }

// Windows localizes this status: read the 3rd CSV column, never compare its words.
func TaskStatus(output string) string {
	r := csv.NewReader(strings.NewReader(strings.TrimSpace(output)))
	r.FieldsPerRecord = -1
	l, err := r.Read()
	if err != nil || len(l) < 3 {
		return ""
	}
	return strings.TrimSpace(l[2])
}

func XMLEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;").Replace(s)
}

// No UserId: a logon trigger without it applies to every user and needs administrator rights.
// conhost --headless: a console program run by the Scheduler would open a window at each logon.
// Limited token, no elevation: the task must run in the user's session, with its pipes.
func TaskXML(binary, sid, conhost, folder string) string {
	command, arguments := binary, "connector --log"
	if conhost != "" {
		command, arguments = conhost, `--headless "`+binary+`" connector --log`
	}
	user := ""
	if sid != "" {
		user = "\n      <UserId>" + XMLEscape(sid) + "</UserId>"
	}
	work := ""
	if folder != "" {
		work = "\n      <WorkingDirectory>" + XMLEscape(folder) + "</WorkingDirectory>"
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.3" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Odea: machine service (odea connector), installed by odea install.</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>` + user + `
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">` + user + `
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + XMLEscape(command) + `</Command>
      <Arguments>` + XMLEscape(arguments) + `</Arguments>` + work + `
    </Exec>
  </Actions>
</Task>
`
}

// schtasks /Create /XML expects UTF-16LE with BOM and CRLF line endings, as the XML declares.
func UTF16LE(s string) []byte {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")
	u := utf16.Encode([]rune(s))
	out := make([]byte, 2, 2+2*len(u))
	out[0], out[1] = 0xFF, 0xFE
	for _, c := range u {
		out = append(out, byte(c), byte(c>>8))
	}
	return out
}

func normalizePathEntry(e, profile string) string {
	e = strings.TrimSpace(strings.Trim(strings.TrimSpace(e), `"`))
	const variable = "%USERPROFILE%"
	if profile != "" && len(e) >= len(variable) && strings.EqualFold(e[:len(variable)], variable) {
		e = profile + e[len(variable):]
	}
	e = strings.ReplaceAll(e, "/", `\`)
	return strings.ToLower(strings.TrimRight(e, `\`))
}

func pathEntries(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, ";")
}

func EntryPresent(value, folder, profile string) bool {
	target := normalizePathEntry(folder, profile)
	for _, e := range pathEntries(value) {
		if e != "" && normalizePathEntry(e, profile) == target {
			return true
		}
	}
	return false
}

// Other entries are kept verbatim, %VAR% references included: they are not expanded on write.
func AddToPath(value, folder, profile string) (string, bool) {
	if EntryPresent(value, folder, profile) {
		return value, false
	}
	v := strings.TrimRight(value, ";")
	if v == "" {
		return folder, true
	}
	return v + ";" + folder, true
}

func RemoveFromPath(value, folder, profile string) (string, bool) {
	target := normalizePathEntry(folder, profile)
	var guard []string
	change := false
	for _, e := range pathEntries(value) {
		if e != "" && normalizePathEntry(e, profile) == target {
			change = true
			continue
		}
		guard = append(guard, e)
	}
	if !change {
		return value, false
	}
	return strings.Join(guard, ";"), true
}

// Waits about 3 s with ping: the line runs with no console to read from.
func DeferredErasureLine(cmd, folder string) string {
	return `"` + cmd + `" /d /c ping -n 4 127.0.0.1 >nul & rmdir /s /q "` + folder + `"`
}
