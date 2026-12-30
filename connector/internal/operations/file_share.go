package operations

import (
	"strconv"

	"odea/shared/apiv3"
)

// shareFile runs `odea file share <source-thread> <n> --to-thread <thread>`:
// the file is not downloaded, the destination message points to it.
func (g *Operations) shareFile(args A, rest []string) (Output, error) {
	what := "odea file share <source-thread> <n> --to-thread <thread>"
	destination, ok := args.Int64("to_thread")
	if !ok || destination <= 0 || len(rest) != 2 || !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
		return Output{}, usage("file share requires <source-thread> <n> and --to-thread <thread>", what)
	}
	if args.Has("to") || args.Bool("force") {
		return Output{}, usage("--to and --force are only valid when downloading a file", what)
	}
	source, err := strconv.ParseInt(rest[0], 10, 64)
	if err != nil {
		return Output{}, usage("source thread number is out of range", what)
	}
	attachment, err := strconv.ParseInt(rest[1], 10, 64)
	if err != nil {
		return Output{}, usage("attachment number is out of range", what)
	}
	thread := strconv.FormatInt(destination, 10)
	var response apiv3.AttachmentUploadResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+thread+"/attachments/shared",
		apiv3.AttachmentShareRequest{SourceThreadID: source, AttachmentID: attachment}, &response)
	if err != nil {
		return Output{}, err
	}
	line := "ok attachment #" + rest[1] + " · " + OneLine(response.Attachment.Name, 100) + " shared from thread " + rest[0] + " to thread " + thread
	if response.Message != nil {
		line += " (#" + strconv.FormatInt(response.Message.ID, 10) + ")"
	}
	return Output{Text: line, Raw: raw}, nil
}
