package operations

import (
	"errors"
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/api"
	"odea/connector/internal/local"
)

// `odea piece <fil> <n> [--vers <chemin>]`. Neither server nor socket: the
// download is an injected function; the file is written in a test folder.

func TestSafeName(t *testing.T) {
	for _, c := range []struct{ name, typ, expected string }{
		{"capture.png", "image/png", "capture.png"},
		{"capture écran.png", "image/png", "capture écran.png"},
		{"../../etc/passwd", "image/png", "passwd"},
		{"C:\\Users\\x\\cap.png", "image/png", "cap.png"},
		{"..", "application/pdf", "piece-12.pdf"},
		{"", "image/webp", "piece-12.webp"},
		{"a\x00b\nc.png", "image/png", "abc.png"},
		{".cache", "image/png", "cache"},
		{"", "application/zip", "piece-12.zip"},
		{"rapport.docx", "application/zip", "rapport.docx"},
	} {
		if got := SafeName(c.name, "12", c.typ); got != c.expected {
			t.Errorf("NomSur(%q) = %q, attendu %q", c.name, got, c.expected)
		}
	}
	if got := SafeName(strings.Repeat("x", 300)+".png", "1", "image/png"); len(got) > 120 || !strings.HasSuffix(got, ".png") {
		t.Errorf("borne : %q", got)
	}
}

func TestAbsolutePath(t *testing.T) {
	base := filepath.FromSlash("/home/x/depot")
	sep := string(filepath.Separator)
	for _, c := range []struct{ toPath, expected string }{
		{"", ""},
		{"capture.png", filepath.Join(base, "capture.png")},
		{"pieces" + sep, filepath.Join(base, "pieces") + sep},
		{filepath.FromSlash("/tmp/a.png"), filepath.FromSlash("/tmp/a.png")},
	} {
		if got := AbsolutePath(c.toPath, base); got != c.expected {
			t.Errorf("CheminAbsolu(%q) = %q, attendu %q", c.toPath, got, c.expected)
		}
	}
}

func fakeFilePath(name, typ string, bytesList string) func(string) (*api.File, error) {
	return func(path string) (*api.File, error) {
		if path != "/api/v3/threads/88/attachments/12" {
			return nil, errors.New("chemin inattendu : " + path)
		}
		return &api.File{Bytes: []byte(bytesList), Type: typ, Name: name}, nil
	}
}

func attachmentOperation(t *testing.T, such func(string) (*api.File, error), args A) (Output, error) {
	t.Helper()
	g := &Operations{download: v3fake.Download(t, such)}
	return g.attachment(args, nil)
}

func TestAttachmentInTempDir(t *testing.T) {
	tmp := t.TempDir()
	s, err := attachmentOperation(t, fakeFilePath("capture.png", "image/png", "\x89PNG-octets"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "_tmp": grammar.Str(tmp)})
	if err != nil {
		t.Fatal(err)
	}
	raw, ok := s.Raw.(attachmentOutputRaw)
	if !ok {
		t.Fatalf("expected attachmentOutputRaw, got %T", s.Raw)
	}
	path := raw.Path
	if filepath.Dir(filepath.Dir(path)) != tmp || filepath.Base(path) != "capture.png" ||
		!strings.HasPrefix(filepath.Base(filepath.Dir(path)), "odea-piece-") {
		t.Errorf("chemin : %s", path)
	}
	b, err := os.ReadFile(path)
	if err != nil || string(b) != "\x89PNG-octets" {
		t.Errorf("contenu : %q %v", b, err)
	}
	if fi, _ := os.Stat(path); fi.Mode().Perm()&0o077 != 0 && os.PathSeparator == '/' {
		t.Errorf("droits : %v", fi.Mode())
	}
	firstOne := strings.SplitN(s.Text, "\n", 2)[0]
	if firstOne != "ok attachment #12 · capture.png · 11 B · image/png → "+path {
		t.Errorf("sortie : %q", s.Text)
	}
	if !strings.Contains(s.Text, "reading tool") || !strings.Contains(s.Text, "without vision") {
		t.Errorf("conseil absent : %q", s.Text)
	}
}

// A ZIP archive is written as is; the advice says Odea does not open it,
// without talking about an image.
func TestArchivedAttachment(t *testing.T) {
	d := t.TempDir()
	s, err := attachmentOperation(t, fakeFilePath("sources.zip", "application/zip", "PK\x03\x04-octets"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(d)})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(d, "sources.zip")
	if b, _ := os.ReadFile(path); string(b) != "PK\x03\x04-octets" {
		t.Fatalf("octets : %q", b)
	}
	if !strings.Contains(s.Text, "ZIP archive") || strings.Contains(s.Text, "image") {
		t.Errorf("conseil archive : %q", s.Text)
	}
}

func TestAttachmentToFileOrFolder(t *testing.T) {
	d := t.TempDir()
	// An existing folder: the attachment's name is added to it.
	s, err := attachmentOperation(t, fakeFilePath("rapport.pdf", "application/pdf", "%PDF-1.4"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(d)})
	if err != nil {
		t.Fatalf("%v %v", s, err)
	}
	if raw, ok := s.Raw.(attachmentOutputRaw); !ok || raw.Path != filepath.Join(d, "rapport.pdf") {
		t.Fatalf("%v %v", s, err)
	}
	if !strings.Contains(s.Text, "PDF") {
		t.Errorf("conseil PDF : %q", s.Text)
	}
	// A file path: written as is.
	f := filepath.Join(d, "copie.pdf")
	if _, err := attachmentOperation(t, fakeFilePath("rapport.pdf", "application/pdf", "%PDF-1.4"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(f)}); err != nil {
		t.Fatal(err)
	}
	// Never overwrite.
	_, err = attachmentOperation(t, fakeFilePath("rapport.pdf", "application/pdf", "%PDF-1.4"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(f)})
	var rl *local.LocalRefusal
	if !errors.As(err, &rl) || rl.Code != "existe" || rl.WhatToDo == "" {
		t.Errorf("écrasement : %v", err)
	}
	// A relative path never gets here (the command makes it absolute):
	// refused.
	_, err = attachmentOperation(t, fakeFilePath("rapport.pdf", "application/pdf", "%PDF-1.4"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str("relatif.pdf")})
	if !errors.As(err, &rl) || rl.Code != "usage" {
		t.Errorf("relatif : %v", err)
	}
}

func TestAttachmentAgoraRefusal(t *testing.T) {
	refusal := api.NewRefusal(404, wireBody{"error": "not_found", "why": "Aucune piece 12 dans le fil 88."})
	_, err := attachmentOperation(t, func(string) (*api.File, error) { return nil, refusal },
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "_tmp": grammar.Str(t.TempDir())})
	var r *api.Refusal
	if !errors.As(err, &r) || r.ErrorName != "not_found" {
		t.Errorf("%v", err)
	}
}

func TestAttachmentForceOverwrite(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "report.pdf")
	if err := os.WriteFile(target, []byte("old-content"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := attachmentOperation(t, fakeFilePath("report.pdf", "application/pdf", "new-content"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(target)})
	var refusal *local.LocalRefusal
	if !errors.As(err, &refusal) || refusal.Code != "existe" || !strings.Contains(refusal.WhatToDo, "--force") {
		t.Fatalf("expected existe refusal mentioning --force, got %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "old-content" {
		t.Fatalf("existing file was modified: %q", got)
	}

	_, err = attachmentOperation(t, fakeFilePath("report.pdf", "application/pdf", "new-content"),
		A{"thread": grammar.Int64(88), "n": grammar.Int64(12), "to": grammar.Str(target), "force": grammar.Bool(true)})
	if err != nil {
		t.Fatalf("unexpected error with --force: %v", err)
	}
	if got, _ := os.ReadFile(target); string(got) != "new-content" {
		t.Fatalf("expected new-content, got %q", got)
	}
	if info, err := os.Lstat(target); err != nil {
		t.Fatal(err)
	} else if os.PathSeparator == '/' && info.Mode().Perm() != 0o600 {
		t.Fatalf("expected mode 0600, got %v", info.Mode().Perm())
	}
}

func TestFileCmdForceOnArchiveRestoreRefused(t *testing.T) {
	ops := &Operations{}
	for _, action := range []string{"archive", "restore"} {
		_, err := ops.fileCmd(A{
			"target": grammar.Str(action),
			"args":   grammar.StrList("88", "12"),
			"force":  grammar.Bool(true),
		}, nil)
		var refusal *local.LocalRefusal
		if !errors.As(err, &refusal) || refusal.Code != "usage" || !strings.Contains(refusal.Why, "--force") {
			t.Errorf("%s --force: expected usage error mentioning --force, got %v", action, err)
		}
	}
}
