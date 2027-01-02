package localserver

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

type tarFixtureEntry struct {
	name     string
	body     string
	typeflag byte
	linkname string
	mode     int64
}

func writeTarGzFixture(t *testing.T, archivePath string, entries []tarFixtureEntry) {
	t.Helper()
	outFile, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create tar.gz: %v", err)
	}
	gzipWriter := gzip.NewWriter(outFile)
	tarWriter := tar.NewWriter(gzipWriter)
	for _, entry := range entries {
		mode := entry.mode
		if mode == 0 {
			mode = 0o644
		}
		flag := entry.typeflag
		if flag == 0 {
			flag = tar.TypeReg
		}
		hdr := &tar.Header{
			Name:     entry.name,
			Mode:     mode,
			Size:     int64(len(entry.body)),
			Typeflag: flag,
			Linkname: entry.linkname,
		}
		if flag != tar.TypeReg {
			hdr.Size = 0
		}
		if err := tarWriter.WriteHeader(hdr); err != nil {
			t.Fatalf("write tar header %s: %v", entry.name, err)
		}
		if flag == tar.TypeReg && len(entry.body) > 0 {
			if _, err := tarWriter.Write([]byte(entry.body)); err != nil {
				t.Fatalf("write tar body %s: %v", entry.name, err)
			}
		}
	}
	if err := tarWriter.Close(); err != nil {
		t.Fatalf("close tar: %v", err)
	}
	if err := gzipWriter.Close(); err != nil {
		t.Fatalf("close gzip: %v", err)
	}
	if err := outFile.Close(); err != nil {
		t.Fatalf("close archive: %v", err)
	}
}

func writeZipFixture(t *testing.T, archivePath string, entries []struct {
	name string
	body string
	mode os.FileMode
}) {
	t.Helper()
	outFile, err := os.Create(archivePath)
	if err != nil {
		t.Fatalf("create zip: %v", err)
	}
	zipWriter := zip.NewWriter(outFile)
	for _, entry := range entries {
		hdr := &zip.FileHeader{Name: entry.name, Method: zip.Deflate}
		if entry.mode != 0 {
			hdr.SetMode(entry.mode)
		}
		writer, err := zipWriter.CreateHeader(hdr)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", entry.name, err)
		}
		if _, err := writer.Write([]byte(entry.body)); err != nil {
			t.Fatalf("write zip entry %s: %v", entry.name, err)
		}
	}
	if err := zipWriter.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := outFile.Close(); err != nil {
		t.Fatalf("close file: %v", err)
	}
}

func TestArchiveExtractorTarSecurityAndLibAlias(t *testing.T) {
	tmp := t.TempDir()
	extractor := ArchiveExtractor{}

	pgArchive := filepath.Join(tmp, "pg.tar.gz")
	writeTarGzFixture(t, pgArchive, []tarFixtureEntry{
		{name: "bin/postgres", body: "pgbin", mode: 0o755},
		{name: "lib/libpq.so.5.17", body: "libpq-payload", mode: 0o755},
		{name: "lib/libpq.so.5", typeflag: tar.TypeSymlink, linkname: "libpq.so.5.17"},
	})
	pgDest := filepath.Join(tmp, "pg-out")
	if err := extractor.ExtractPostgres(pgArchive, pgDest); err != nil {
		t.Fatalf("ExtractPostgres valid: %v", err)
	}
	aliasInfo, err := os.Lstat(filepath.Join(pgDest, "lib", "libpq.so.5"))
	if err != nil || !aliasInfo.Mode().IsRegular() {
		t.Fatalf("expected libpq.so.5 materialized as regular file, got %v %v", aliasInfo, err)
	}

	if err := extractor.ExtractBundle(pgArchive, filepath.Join(tmp, "bundle-refuses-symlink")); err == nil {
		t.Fatal("expected ExtractBundle to refuse any symlink")
	}

	badArchives := []struct {
		name  string
		entry tarFixtureEntry
	}{
		{"zip-slip", tarFixtureEntry{name: "../escape.txt", body: "evil"}},
		{"absolute", tarFixtureEntry{name: "/etc/passwd", body: "evil"}},
		{"backslash", tarFixtureEntry{name: `bin\..\evil`, body: "evil"}},
		{"drive-letter", tarFixtureEntry{name: "C:/evil.txt", body: "evil"}},
		{"hardlink", tarFixtureEntry{name: "bin/h", typeflag: tar.TypeLink, linkname: "bin/postgres"}},
		{"escaping-lib-symlink", tarFixtureEntry{name: "lib/bad.so", typeflag: tar.TypeSymlink, linkname: "../bin/postgres"}},
		{"bin-symlink", tarFixtureEntry{name: "bin/bad", typeflag: tar.TypeSymlink, linkname: "postgres"}},
	}
	for _, tc := range badArchives {
		t.Run(tc.name, func(t *testing.T) {
			arc := filepath.Join(tmp, tc.name+".tar.gz")
			writeTarGzFixture(t, arc, []tarFixtureEntry{tc.entry})
			if err := extractor.ExtractPostgres(arc, filepath.Join(tmp, "out-"+tc.name)); err == nil {
				t.Fatalf("expected refusal for %s", tc.name)
			}
		})
	}
}

func TestArchiveExtractorResolvesChainedLibAliasesInAnyOrder(t *testing.T) {
	tmp := t.TempDir()
	archivePath := filepath.Join(tmp, "chain.tar.gz")
	writeTarGzFixture(t, archivePath, []tarFixtureEntry{
		{name: "lib/libpq.so", typeflag: tar.TypeSymlink, linkname: "libpq.so.5"},
		{name: "lib/libpq.so.5", typeflag: tar.TypeSymlink, linkname: "libpq.so.5.17"},
		{name: "lib/libpq.so.5.17", body: "libpq-payload", mode: 0o755},
	})
	dest := filepath.Join(tmp, "out")
	if err := (ArchiveExtractor{}).ExtractPostgres(archivePath, dest); err != nil {
		t.Fatalf("ExtractPostgres chained aliases: %v", err)
	}
	for _, name := range []string{"libpq.so", "libpq.so.5", "libpq.so.5.17"} {
		libPath := filepath.Join(dest, "lib", name)
		info, err := os.Lstat(libPath)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("expected %s as a regular file, got %v %v", name, info, err)
		}
		if body, err := os.ReadFile(libPath); err != nil || string(body) != "libpq-payload" {
			t.Fatalf("%s content = %q, %v", name, body, err)
		}
	}
}

func TestArchiveExtractorRefusesCyclicLibAliases(t *testing.T) {
	tmp := t.TempDir()
	archivePath := filepath.Join(tmp, "cycle.tar.gz")
	writeTarGzFixture(t, archivePath, []tarFixtureEntry{
		{name: "lib/a.so", typeflag: tar.TypeSymlink, linkname: "b.so"},
		{name: "lib/b.so", typeflag: tar.TypeSymlink, linkname: "a.so"},
	})
	if err := (ArchiveExtractor{}).ExtractPostgres(archivePath, filepath.Join(tmp, "out")); err == nil {
		t.Fatal("expected refusal of cyclic lib aliases")
	}
}

func TestArchiveExtractorZipSecurityAndLimits(t *testing.T) {
	tmp := t.TempDir()

	validZip := filepath.Join(tmp, "valid.zip")
	writeZipFixture(t, validZip, []struct {
		name string
		body string
		mode os.FileMode
	}{
		{name: "odea-server.exe", body: "bin", mode: 0o755},
		{name: "web/index.html", body: "<html></html>", mode: 0o644},
	})
	dest := filepath.Join(tmp, "ok")
	if err := (ArchiveExtractor{}).ExtractBundle(validZip, dest); err != nil {
		t.Fatalf("ExtractBundle zip valid: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "web", "index.html")); err != nil {
		t.Fatalf("missing extracted web/index.html: %v", err)
	}

	slipZip := filepath.Join(tmp, "slip.zip")
	writeZipFixture(t, slipZip, []struct {
		name string
		body string
		mode os.FileMode
	}{
		{name: "../outside.txt", body: "evil", mode: 0o644},
	})
	if err := (ArchiveExtractor{}).ExtractBundle(slipZip, filepath.Join(tmp, "slip-out")); err == nil {
		t.Fatal("expected zip-slip refusal")
	}

	symlinkZip := filepath.Join(tmp, "symlink.zip")
	writeZipFixture(t, symlinkZip, []struct {
		name string
		body string
		mode os.FileMode
	}{
		{name: "link", body: "/etc/passwd", mode: os.ModeSymlink | 0o777},
	})
	if err := (ArchiveExtractor{}).ExtractBundle(symlinkZip, filepath.Join(tmp, "sym-out")); err == nil {
		t.Fatal("expected zip symlink refusal")
	}

	if err := (ArchiveExtractor{MaxBytes: 5}).ExtractBundle(validZip, filepath.Join(tmp, "limit-bytes")); err == nil {
		t.Fatal("expected refusal when zip exceeds MaxBytes")
	}
	if err := (ArchiveExtractor{MaxEntries: 1}).ExtractBundle(validZip, filepath.Join(tmp, "limit-entries")); err == nil {
		t.Fatal("expected refusal when zip exceeds MaxEntries")
	}
}
