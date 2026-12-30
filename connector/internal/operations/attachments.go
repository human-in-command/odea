// The attachment operations.
//
// `odea attachment <thread> <n> [--to <path>]`. A "pull" model: the carrier
// message announces the attachment and this command; the agent fetches it
// when it wants. The connector downloads it (machine token, on behalf of the
// session: the thread's scope applies), writes it and returns its path — it
// pushes nothing on its own.
//
// `odea attach <thread> <path>` (at the end of the file): the agent drops a
// local file like the human at the interface; the connector reads it and
// sends it on behalf of the session.
package operations

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"odea/connector/internal/api"
	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

// TempKey: the private argument Handle adds to the validated arguments —
// the command's temporary folder (its TMPDIR, not the connector's).
const TempKey = "_tmp"

var extensions = map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif",
	"image/webp": ".webp", "application/pdf": ".pdf", "application/zip": ".zip"}

// Download: a binary GET on behalf of the session (injected by Handle).
type Download func(path string) (*api.File, error)

type attachmentOutputRaw struct {
	Thread     grammar.ArgValue `json:"fil"`
	Attachment grammar.ArgValue `json:"piece"`
	Name       string           `json:"nom"`
	Type       string           `json:"type"`
	Size       int              `json:"taille"`
	Path       string           `json:"chemin"`
}

type uploadMessageRaw struct {
	Upload  json.RawMessage `json:"depot"`
	Message json.RawMessage `json:"message"`
}

// SafeName: the file name of an attachment — last segment (/ or \), without
// control characters or path punctuation, without a leading dot, bounded;
// `piece-<n>.<ext>` if nothing remains.
func SafeName(name, n, typ string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndexByte(name, '/'); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune("\"'`;:<>|*?", r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimLeft(strings.TrimSpace(name), ". ")
	if name == "" {
		name = "piece-" + n + extensions[typ]
	}
	if len(name) > apiv3.AttachmentNameMaxLen {
		ext := filepath.Ext(name)
		guard := []rune(strings.TrimSuffix(name, ext))
		for len(string(guard))+len(ext) > apiv3.AttachmentNameMaxLen && len(guard) > 0 {
			guard = guard[:len(guard)-1]
		}
		name = string(guard) + ext
	}
	return name
}

// AbsolutePath: `--vers` made absolute from the command's current folder
// (the connector runs elsewhere); a final separator ("a folder") is kept.
// Empty: empty.
func AbsolutePath(toPath, current string) string {
	if toPath == "" || filepath.IsAbs(toPath) {
		return toPath
	}
	abs := filepath.Join(current, toPath)
	if strings.HasSuffix(toPath, string(filepath.Separator)) || strings.HasSuffix(toPath, "/") {
		abs += string(filepath.Separator)
	}
	return abs
}

func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// destination: the file to write. Without `vers`, a new temporary folder
// under `tmp`; a folder (existing, or noted with a final separator) receives
// the attachment's name; otherwise `vers` is the file itself.
func destination(toPath, tmp, name string) (string, error) {
	if toPath == "" {
		if tmp == "" || !filepath.IsAbs(tmp) {
			tmp = os.TempDir()
		}
		d, err := os.MkdirTemp(tmp, "odea-piece-")
		if err != nil {
			return "", &local.LocalRefusal{Code: "ecriture", Why: "cannot create temporary folder (" + errText(err) + ")",
				WhatToDo: "pass a folder to write to: odea attachment <thread> <n> --to <folder>"}
		}
		return filepath.Join(d, name), nil
	}
	if !filepath.IsAbs(toPath) {
		return "", usage("--to expects an absolute path (got: "+toPath+")",
			"run through the odea command, which resolves it from the current folder")
	}
	if strings.HasSuffix(toPath, string(filepath.Separator)) || strings.HasSuffix(toPath, "/") {
		if err := os.MkdirAll(toPath, 0o700); err != nil {
			return "", &local.LocalRefusal{Code: "ecriture", Why: "cannot create folder (" + errText(err) + ")",
				WhatToDo: "choose another folder with --to"}
		}
		return filepath.Join(toPath, name), nil
	}
	if isDir(toPath) {
		return filepath.Join(toPath, name), nil
	}
	return toPath, nil
}

func errText(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func write(path string, bytesList []byte, force bool) error {
	if !force {
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, os.ErrExist) {
			return &local.LocalRefusal{Code: "existe", Why: path + " already exists",
				WhatToDo: "pass --force to overwrite it, choose another path with --to, or use the default (a fresh temporary folder)"}
		}
		if err != nil {
			return &local.LocalRefusal{Code: "ecriture", Why: "cannot write to " + path + " (" + errText(err) + ")",
				WhatToDo: "choose another path with --to"}
		}
		if _, err := f.Write(bytesList); err != nil {
			_ = f.Close()
			_ = os.Remove(path)
			return &local.LocalRefusal{Code: "ecriture", Why: "write interrupted (" + errText(err) + ")",
				WhatToDo: "free up space or choose another path with --to"}
		}
		return f.Close()
	}
	if err := checkOverwriteTarget(path); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".odea-tmp-*")
	if err != nil {
		return &local.LocalRefusal{Code: "ecriture", Why: "cannot create temporary file in " + dir + " (" + errText(err) + ")",
			WhatToDo: "choose another path with --to"}
	}
	tmpPath := tmpFile.Name()
	if _, err := tmpFile.Write(bytesList); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return &local.LocalRefusal{Code: "ecriture", Why: "write interrupted (" + errText(err) + ")",
			WhatToDo: "free up space or choose another path with --to"}
	}
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return &local.LocalRefusal{Code: "ecriture", Why: "cannot sync " + tmpPath + " (" + errText(err) + ")",
			WhatToDo: "free up space or choose another path with --to"}
	}
	if err := tmpFile.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return &local.LocalRefusal{Code: "ecriture", Why: "cannot close " + tmpPath + " (" + errText(err) + ")",
			WhatToDo: "choose another path with --to"}
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		_ = os.Remove(tmpPath)
		return &local.LocalRefusal{Code: "ecriture", Why: "cannot set permissions on " + tmpPath + " (" + errText(err) + ")",
			WhatToDo: "choose another path with --to"}
	}
	if err := checkOverwriteTarget(path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return &local.LocalRefusal{Code: "ecriture", Why: "cannot replace " + path + " (" + errText(err) + ")",
			WhatToDo: "choose another path with --to"}
	}
	return nil
}

func checkOverwriteTarget(path string) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &local.LocalRefusal{Code: "ecriture", Why: "cannot inspect " + path + " (" + errText(err) + ")",
			WhatToDo: "choose another path with --to"}
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return &local.LocalRefusal{Code: "ecriture", Why: path + " is a symlink",
			WhatToDo: "choose another path with --to (symlinks are never overwritten)"}
	}
	if !info.Mode().IsRegular() {
		return &local.LocalRefusal{Code: "ecriture", Why: path + " is not a regular file",
			WhatToDo: "choose another path with --to"}
	}
	return nil
}

// advice: what to do with the file next.
func advice(typ string) string {
	if typ == "application/octet-stream" {
		// a file Odea does not recognize by its content (text, Markdown,
		// other archive…), written as is.
		return "A file written as is: Odea does not open it. Read it with the right tool " +
			"(Claude Code: Read on this path for text)."
	}
	if typ == "application/zip" {
		return "A ZIP archive (Office files are ZIPs), written as is: Odea does not open it. " +
			"Unzip or open it with the right tool if needed."
	}
	if typ == "application/pdf" {
		return "Open it with your PDF reading tool (Claude Code: Read on this path)."
	}
	return "Open it with your image reading tool (Claude Code: Read on this path); " +
		"a model without vision will not see the image."
}

func readableSize(n int) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%d KB", (n+512)/1024)
	}
	mb := fmt.Sprintf("%.1f", float64(n)/(1024*1024))
	return strings.TrimSuffix(mb, ".0") + " MB"
}

func (g *Operations) attachment(a A, _ *string) (Output, error) {
	if g.download == nil {
		return Output{}, &OperationError{"TelechargementIndisponible"}
	}
	thread, n := a.String("thread"), a.String("n")
	f, err := g.download("/api/v3/threads/" + thread + "/attachments/" + n)
	if errors.Is(err, api.ErrTooLarge) {
		return Output{}, &local.LocalRefusal{Code: "piece_trop_grosse", Why: err.Error(),
			WhatToDo: "ask the author for a smaller attachment"}
	}
	if err != nil {
		return Output{}, err
	}
	name := SafeName(f.Name, n, f.Type)
	path, err := destination(a.String("to"), a.String(TempKey), name)
	if err != nil {
		return Output{}, err
	}
	if err := write(path, f.Bytes, a.Bool("force")); err != nil {
		return Output{}, err
	}
	raw := attachmentOutputRaw{
		Thread:     a["thread"],
		Attachment: a["n"],
		Name:       name,
		Type:       f.Type,
		Size:       len(f.Bytes),
		Path:       path,
	}
	return Output{Text: "ok attachment #" + n + " · " + name + " · " + readableSize(len(f.Bytes)) + " · " +
		f.Type + " → " + path + "\n" + advice(f.Type), Raw: raw}, nil
}

// -- attach ------------------------------------------------------------

// RepositoryType: the Content-Type of a deposit. Odea reads the type from the
// first bytes, never from this header or from the name.
const RepositoryType = "application/octet-stream"

// Deposit: a binary POST on behalf of the session (injected by Handle);
// returns Odea's JSON response.
type Deposit func(path string, bytesList []byte) (json.RawMessage, error)

// ReadFile: the file to attach, `path` absolute (the command completes
// it from its current folder). Local refusals, before any send: not found,
// not a file, unreadable, bigger than `max` (the connector's cap; Odea's,
// lower, is said in its refusal). An empty file leaves: Odea refuses it as
// `piece_vide`, as at the interface.
func ReadFile(path string, max int64) ([]byte, error) {
	if !filepath.IsAbs(path) {
		return nil, usage("file path must be absolute (got: "+path+")",
			"run through the odea command, which resolves it from the current folder")
	}
	fi, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, &local.LocalRefusal{Code: "introuvable", Why: path + " does not exist",
			WhatToDo: "check the path (relative: from the command's current folder)"}
	}
	if err != nil {
		return nil, &local.LocalRefusal{Code: "illisible", Why: path + " is unreadable (" + errText(err) + ")",
			WhatToDo: "check permissions on the file and its folders"}
	}
	if !fi.Mode().IsRegular() {
		return nil, &local.LocalRefusal{Code: "pas_un_fichier", Why: path + " is not a file",
			WhatToDo: "attach a file; a folder can be attached as an archive (ZIP, tar…)"}
	}
	if fi.Size() > max {
		return nil, &local.LocalRefusal{Code: "piece_trop_grosse",
			Why:      path + " is " + readableSize(int(fi.Size())) + ", above the connector cap (" + readableSize(int(max)) + ")",
			WhatToDo: "shrink the file (recompress image, split PDF, split archive)"}
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, &local.LocalRefusal{Code: "illisible", Why: path + " is unreadable (" + errText(err) + ")",
			WhatToDo: "check file permissions"}
	}
	defer f.Close()
	bytesList, err := io.ReadAll(io.LimitReader(f, max+1))
	if err != nil {
		return nil, &local.LocalRefusal{Code: "illisible", Why: "interrupted read of " + path + " (" + errText(err) + ")",
			WhatToDo: "retry; the file may be changing while being read"}
	}
	if int64(len(bytesList)) > max {
		return nil, &local.LocalRefusal{Code: "piece_trop_grosse", Why: path + " grew while being read, above " + readableSize(int(max)),
			WhatToDo: "attach the file once finished"}
	}
	return bytesList, nil
}

// joinPath: the file dropped as an attachment (same route, same rules as the
// interface: type read from the content, cap, cleaned name, guard, carrier
// message), then the text, if any, as an ordinary message — the interface's
// order. A refused text does not cancel the attachment: the output says
// both.
func (g *Operations) joinPath(a A, text *string) (Output, error) {
	if g.depositFile == nil {
		return Output{}, &OperationError{"DepotIndisponible"}
	}
	thread, path := a.String("thread"), a.String("path")
	bytesList, err := ReadFile(path, apiv3.AttachmentMaxBytes)
	if err != nil {
		return Output{}, err
	}
	name := a.String("name")
	if name == "" {
		name = filepath.Base(path)
	}
	params := append([]Param{{"name", name}}, secretParams(a)...)
	if a.Has("display") {
		params = append(params, Param{"display", a.String("display")})
	}
	r, err := g.depositFile("/api/v3/threads/"+thread+"/attachments"+Q(params...), bytesList)
	if err != nil {
		return Output{}, err
	}
	var o apiv3.AttachmentUploadResponse
	if err := decodeContentValue(r, &o); err != nil {
		return Output{}, err
	}
	p := o.Attachment
	attID := p.ID
	if attID == 0 {
		attID = decodeFieldFromRaw[int64](r, "id")
	}
	var msgID int64
	var msgDisplay string
	if o.Message != nil {
		msgID = o.Message.ID
		msgDisplay = string(o.Message.Display)
	}
	line := "ok attachment #" + strconv.FormatInt(attID, 10) + " · " + p.Name + " · " + readableSize(int(p.Size)) + " · " +
		p.Type + large(msgDisplay) + " · thread " + thread + " (#" + strconv.FormatInt(msgID, 10) + ")"
	if text == nil || local.StripPy(*text) == "" {
		out := Output{Text: line}
		if r != nil {
			out.Raw = r
		}
		return out, nil
	}
	rm, rawM, err := g.post(thread, writeRequest{Content: text}, a.Bool("secret_ok"))
	raw := uploadMessageRaw{Upload: r, Message: rawM}
	var ra *api.Refusal
	if errors.As(err, &ra) {
		return Output{Text: line + "\n" + AgoraRefusal(ra) + Hint(ra, a) +
			" — the attachment is uploaded, only the message failed: odea write " + thread + " to send it",
			Raw: raw, Code: grammar.REFUSAL}, nil
	}
	if err != nil {
		return Output{}, err
	}
	lines := append([]string{line + " ; message #" + fmt.Sprintf("%d", rm.Message.ID)}, formatReminders(rm.Reminders)...)
	return Output{Text: attached(lines), Raw: raw}, nil
}

// `odea archive-file <thread> <document|attachment> <n>` and `restore-file`
// (they replace deletion): nothing is erased. A document goes through
// document archiving; an attachment, a POST without a body that the server
// judges (403 `pas_deposant` for another's attachment) and which says
// `already`.
func (g *Operations) archiveFile(a A, _ *string) (Output, error) {
	return g.setFileArchive(a, "archiver")
}

func (g *Operations) restoreFile(a A, _ *string) (Output, error) {
	return g.setFileArchive(a, "restaurer")
}

func (g *Operations) setFileArchive(a A, action string) (Output, error) {
	if a.String("kind") != "attachment" {
		return g.setArchive(a, action)
	}
	var r apiv3.AttachmentArchiveResponse
	raw, err := g.sendTyped("POST", "/api/v3/threads/"+a.String("thread")+"/attachments/"+a.String("n")+"/"+routeAction[action], nil, &r)
	if err != nil {
		return Output{}, err
	}
	done := map[string]string{"archiver": "archived", "restaurer": "restored"}[action]
	if r.Already {
		return Output{Text: "already " + done, Raw: raw}, nil
	}
	return Output{Text: "attachment \"" + OneLine(r.Name, 100) + "\" " + done, Raw: raw}, nil
}
