package apiv3

import "strings"

type AcceptedAccess struct {
	Provider   string               `json:"provider"`
	AccessMode AccessMode           `json:"access_mode"`
	Delivery   KeyDeliveryMechanism `json:"delivery"`
}

func (a AcceptedAccess) Usable() bool {
	return a.Delivery == KeyDeliveryToolManaged || a.Delivery == KeyDeliveryPerProcessEnv
}

func NormalizeAcceptedAccess(entries []AcceptedAccess) []AcceptedAccess {
	out := make([]AcceptedAccess, 0, len(entries))
	for _, entry := range entries {
		entry.Provider = strings.ToLower(strings.TrimSpace(entry.Provider))
		if entry.Provider != "" && entry.AccessMode.Valid() && entry.Delivery.Valid() {
			out = append(out, entry)
		}
	}
	return out
}
