package operations

import (
	"odea/connector/internal/grammar"
	"odea/shared/apiv3"
)

// -- file command (`odea file` / `agora fichier`) --

func numberWord(word string) string {
	if len(word) > 1 && word[0] == '#' && word[1] >= '0' && word[1] <= '9' && isPositiveInt(word[1:]) {
		return word[1:]
	}
	return word
}

func (g *Operations) fileCmd(a A, _ *string) (Output, error) {
	target := numberWord(a.String("target"))
	rest := stringArgs(a)
	for i := range rest {
		rest[i] = numberWord(rest[i])
	}
	if target == "download" {
		what := "odea file <thread> <n> [--to <path>]"
		if len(rest) == 2 && isPositiveInt(rest[0]) && isPositiveInt(rest[1]) {
			what = "odea file " + rest[0] + " " + rest[1] + " [--to <path>]"
		}
		return Output{}, usage("unknown file action download", what)
	}
	if isPositiveInt(target) {
		if len(rest) != 1 || !isPositiveInt(rest[0]) {
			return Output{}, usage("file download requires <thread> <n>", "odea file <thread> <n> [--to <path>]")
		}
		dlArgs := A{
			"thread": grammar.Str(target),
			"n":      grammar.Str(rest[0]),
			"to":     a["to"],
			"force":  a["force"],
			TempKey:  a[TempKey],
		}
		return g.attachment(dlArgs, nil)
	}
	if target == "share" {
		return g.shareFile(a, rest)
	}
	if a.Has("to_thread") {
		return Output{}, usage("--to-thread is only valid with share", "odea file share <source-thread> <n> --to-thread <thread>")
	}
	act := ""
	switch target {
	case "archive", "archiver":
		act = "archive"
	case "restore", "restaurer":
		act = "restore"
	default:
		return Output{}, usage("unknown file action "+target, "odea file <thread> <n> [--to <path>] | odea file archive|restore <thread> <n> | odea file share <source-thread> <n> --to-thread <thread>")
	}
	if a.Bool("force") {
		return Output{}, usage("--force is only valid when downloading a file", "odea file "+act+" <thread> <n>")
	}
	if len(rest) != 2 || !isPositiveInt(rest[0]) || !isPositiveInt(rest[1]) {
		return Output{}, usage("file "+act+" requires <thread> <n>", "odea file "+act+" <thread> <n>")
	}
	var r apiv3.AttachmentArchiveResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+rest[0]+"/attachments/"+rest[1]+"/"+act, nil, &r)
	if err != nil {
		return Output{}, err
	}
	done := "archived"
	if act == "restore" {
		done = "restored"
	}
	if r.Already {
		return Output{Text: "already " + done, Raw: raw}, nil
	}
	return Output{Text: "file \"" + OneLine(r.Name, 100) + "\" " + done, Raw: raw}, nil
}
