package operations

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

func (g *Operations) acceptTool(args A, _ *string) (Output, error) {
	body := struct {
		Tool    string `json:"tool"`
		Machine string `json:"machine,omitempty"`
	}{
		Tool:    strings.TrimSpace(args.String("tool")),
		Machine: strings.TrimSpace(args.String("machine")),
	}
	if body.Tool == "" {
		return Output{}, usage("the tool is missing", "odea accept-tool <tool> [--machine <machine>]")
	}
	accepted, raw, err := answeredRuntime[apiv3.AcceptFreeToolResponse](g, "POST", "/api/v3/machines/tools/accept", body)
	if err != nil {
		return Output{}, err
	}
	return Output{
		Text: fmt.Sprintf("ok tool %s accepted on %s by %s", accepted.Tool, accepted.Machine, accepted.DecidedBy),
		Raw:  raw,
	}, nil
}
