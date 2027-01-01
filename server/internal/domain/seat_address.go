package domain

import (
	"strconv"
	"strings"
	"unicode"
)

const seatAddressPrefix = "crew:"

func SeatAddress(crewID int64, key SeatKey) string {
	return seatAddressPrefix + strconv.FormatInt(crewID, 10) + "/" + string(key)
}

func ParseSeatAddress(address string) (int64, SeatKey, bool) {
	rest, found := strings.CutPrefix(address, seatAddressPrefix)
	if !found {
		return 0, "", false
	}
	number, name, found := strings.Cut(rest, "/")
	if !found || !validSeatAddressKey(name) {
		return 0, "", false
	}
	crewID, err := strconv.ParseInt(number, 10, 64)
	if err != nil || crewID <= 0 || strconv.FormatInt(crewID, 10) != number {
		return 0, "", false
	}
	return crewID, SeatKey(name), true
}

func validSeatAddressKey(name string) bool {
	return name != "" && !strings.ContainsFunc(name, func(char rune) bool {
		return unicode.IsSpace(char) || strings.ContainsRune("/@#:", char)
	})
}
