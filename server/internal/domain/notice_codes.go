package domain

// The server sends the code; the screen writes the sentence in the language of the person.
// So rewording a sentence never breaks its translation.
type NoticeCode string

const (
	NoticeNoPushDeliverer       NoticeCode = "no_push_deliverer"
	NoticeNoOpenOrSpawn         NoticeCode = "no_open_or_spawn"
	NoticeNoActiveConnector     NoticeCode = "no_active_connector"
	NoticeNoConnectorHost       NoticeCode = "no_connector_host"
	NoticeNoMachineReadsAccount NoticeCode = "no_machine_reads_account"
	NoticeSessionEnded          NoticeCode = "session_ended"
	NoticeNotDeclared           NoticeCode = "not_declared"
	NoticeNoAccountAttached     NoticeCode = "no_account_attached"
	NoticeToolToConfirm         NoticeCode = "tool_to_confirm"
	NoticeToolExcluded          NoticeCode = "tool_excluded"
)

func NoticeCodeFromConnectorReason(reason string) NoticeCode {
	switch NoticeCode(reason) {
	case NoticeToolToConfirm:
		return NoticeToolToConfirm
	case NoticeToolExcluded:
		return NoticeToolExcluded
	default:
		return ""
	}
}

// AllNoticeCodes is the closed list of notice codes, in declaration order. The screens
// write one sentence for each (`NOTICE_CODES` in `web/js/i18n-pure.js`, pinned by a front test).
func AllNoticeCodes() []NoticeCode {
	return []NoticeCode{
		NoticeNoPushDeliverer, NoticeNoOpenOrSpawn, NoticeNoActiveConnector, NoticeNoConnectorHost,
		NoticeNoMachineReadsAccount, NoticeSessionEnded, NoticeNotDeclared, NoticeNoAccountAttached,
		NoticeToolToConfirm, NoticeToolExcluded,
	}
}
