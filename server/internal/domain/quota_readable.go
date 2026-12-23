package domain

import (
	"encoding/json"
	"strings"
	"time"

	"odea/shared/apiv3"
)

const quotaReadCapKey = "odea/account.quota.read"

// QuotaReadable describes whether a tool account's quotas can be read by at
// least one machine, and the structured code/reason when they cannot.
type QuotaReadable struct {
	State  string
	Code   apiv3.QuotaReadCode
	Reason string
}

// EvaluateQuotaReadable computes the quota_readable state from an account's
// merged capabilities and its latest measured quota timestamp.
//
// When missing/missing_codes declares odea/account.quota.read absent and
// present does not declare it, the account is always reported as unmeasured
// ("no") even if an observed (turn-refusal) window was recently recorded.
func EvaluateQuotaReadable(caps apiv3.Capabilities, latestMeasured *time.Time, _ time.Time) QuotaReadable {
	absentReason := caps.MissingText(quotaReadCapKey)
	missingCode := extractMissingQuotaCode(caps)
	_, present := caps.Present[quotaReadCapKey]

	if (absentReason != "" || missingCode != "") && !present {
		if missingCode == "" {
			missingCode = apiv3.QuotaReadUnmeasured
		}
		return QuotaReadable{
			State:  "no",
			Code:   missingCode,
			Reason: absentReason,
		}
	}
	if present || latestMeasured != nil {
		return QuotaReadable{State: "yes"}
	}
	return QuotaReadable{
		State:  "no",
		Code:   apiv3.QuotaReadNoMachine,
		Reason: "no machine reads this account",
	}
}

// ExtractMachineErrorCode returns the normalized QuotaReadCode for a machine
// entry in capabilities, falling back to missing_codes when an error string is
// present without an explicit machine error_code.
func ExtractMachineErrorCode(machine apiv3.AccountMachine, caps apiv3.Capabilities) apiv3.QuotaReadCode {
	if code := apiv3.NormalizeQuotaReadCode(machine.ErrorCode); code != "" {
		return code
	}
	if machineErrorText(machine) != "" {
		return extractMissingQuotaCode(caps)
	}
	return ""
}

func extractMissingQuotaCode(caps apiv3.Capabilities) apiv3.QuotaReadCode {
	return apiv3.NormalizeQuotaReadCode(string(caps.MissingCodes[quotaReadCapKey]))
}

// machineErrorText is the machine entry's error, trimmed, "" when it is not a text.
func machineErrorText(machine apiv3.AccountMachine) string {
	var s string
	if json.Unmarshal(machine.Error, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}
