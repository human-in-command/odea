package machine

// The exception name Python raises on Windows for this Win32 or Winsock code (” for a plain OSError).
func WindowsErrorName(code uintptr) string {
	switch code {
	case 10061:
		return "ConnectionRefusedError"
	case 2, 3:
		return "FileNotFoundError"
	case 5, 10013:
		return "PermissionError"
	case 10054:
		return "ConnectionResetError"
	case 10053:
		return "ConnectionAbortedError"
	case 109, 232:
		return "BrokenPipeError"
	case 10060, 121:
		return "TimeoutError"
	}
	return ""
}
