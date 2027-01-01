package installation

import "odea/connector/internal/contract"

func LinkLocation(m contract.Machine) string { return m.PointerPath().Location() }

func SetLink(m contract.Machine, binary string) (string, error) {
	return m.PointerPath().Install(binary)
}

func RemoveLink(m contract.Machine, binary string) (string, error) {
	return m.PointerPath().Remove(binary)
}

func VerifyLink(m contract.Machine, binary string) string {
	return m.PointerPath().Verify(binary)
}
