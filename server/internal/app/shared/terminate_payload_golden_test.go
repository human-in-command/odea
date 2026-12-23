package shared

import (
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The golden bytes of a terminate action, fixed on what the untyped map wrote
// (#1785).
func TestTerminateActionParamsGolden(t *testing.T) {
	pid := 4242
	launched := &domain.Action{ID: 77, Result: []byte(`{"job":" bg-1 ","session_key":" sk "}`)}
	nested := &domain.Action{ID: 88, Result: []byte(`{"job":5,"data":{"job":"bg-2"}}`)}
	for _, c := range []struct {
		name, want string
		in         TerminatePayloadInput
	}{
		{"launch", `{"end_reason":"handoff","handoff_id":9,"job":"bg-1","launch":77,"machine_id":3,"mode":"launch","reason":"done","session_id":10,"session_key":"sk","tool":"claude-code"}`,
			TerminatePayloadInput{MachineID: 3, SessionID: 10, Tool: "claude-code", PID: &pid, CWD: "/srv", Code: "c10", Reason: " done ", EndReason: apiv3.SessionEndHandoff, HandoffID: 9, SpawnAct: launched}},
		{"launch, nested job", `{"end_reason":"stop_requested","job":"bg-2","launch":88,"machine_id":3,"mode":"launch","session_id":10,"session_key":"","tool":""}`,
			TerminatePayloadInput{MachineID: 3, SessionID: 10, EndReason: apiv3.SessionEndStopRequested, SpawnAct: nested}},
		{"outside launch by key", `{"code":"c12","cwd":"/home/dev","end_reason":"stop_requested","machine_id":3,"mode":"outside_launch","pid":4242,"session_id":12,"session_key":"sk-12","tool":"claude-code","via":"key"}`,
			TerminatePayloadInput{MachineID: 3, SessionID: 12, Tool: "claude-code", SessionKey: " sk-12 ", Code: "c12", PID: &pid, CWD: "/home/dev", EndReason: apiv3.SessionEndStopRequested}},
		{"outside launch by pid", `{"end_reason":"stop_requested","machine_id":0,"mode":"outside_launch","pid":4242,"session_id":0,"session_key":"","tool":"","via":"pid"}`,
			TerminatePayloadInput{PID: &pid, EndReason: apiv3.SessionEndStopRequested}},
	} {
		got, err := MarshalTerminateActionParams(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != c.want {
			t.Errorf("%s: parameters changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}
