package localserver

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const (
	MaxExtractedBytes = 512 << 20
	MaxArchiveEntries = 20000
	maxLibAliasDepth  = 8
)

type deferredLibAlias struct {
	aliasPath  string
	targetPath string
}

type ArchiveExtractor struct {
	MaxBytes   int64
	MaxEntries int
}

func (e ArchiveExtractor) maxBytes() int64 {
	if e.MaxBytes > 0 {
		return e.MaxBytes
	}
	return MaxExtractedBytes
}

func (e ArchiveExtractor) maxEntries() int {
	if e.MaxEntries > 0 {
		return e.MaxEntries
	}
	return MaxArchiveEntries
}

func (e ArchiveExtractor) ExtractBundle(archivePath, destDir string) error {
	return e.extract(archivePath, destDir, false)
}

func (e ArchiveExtractor) ExtractPostgres(archivePath, destDir string) error {
	return e.extract(archivePath, destDir, true)
}

func (e ArchiveExtractor) extract(archivePath, destDir string, allowLibAlias bool) error {
	absDest, err := filepath.Abs(destDir)
	if err != nil {
		return fmt.Errorf("resolve destination %s: %w", destDir, err)
	}
	if err := os.MkdirAll(absDest, 0o700); err != nil {
		return fmt.Errorf("create destination %s: %w", absDest, err)
	}
	lowerPath := strings.ToLower(archivePath)
	switch {
	case strings.HasSuffix(lowerPath, ".tar.gz"), strings.HasSuffix(lowerPath, ".tgz"):
		return e.extractTarGz(archivePath, absDest, allowLibAlias)
	case strings.HasSuffix(lowerPath, ".zip"):
		return e.extractZip(archivePath, absDest)
	default:
		return fmt.Errorf("unsupported archive format: %s", filepath.Base(archivePath))
	}
}

func (e ArchiveExtractor) extractTarGz(archivePath, absDest string, allowLibAlias bool) error {
	archiveFile, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer func() { _ = archiveFile.Close() }()

	gzipReader, err := gzip.NewReader(archiveFile)
	if err != nil {
		return fmt.Errorf("open gzip %s: %w", archivePath, err)
	}
	defer func() { _ = gzipReader.Close() }()

	tarReader := tar.NewReader(gzipReader)
	var totalBytes int64
	var entryCount int
	var aliases []deferredLibAlias

	for {
		header, err := tarReader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("read tar %s: %w", archivePath, err)
		}
		entryCount++
		if entryCount > e.maxEntries() {
			return fmt.Errorf("archive exceeds maximum entry count (%d)", e.maxEntries())
		}
		cleanRel, targetPath, err := confineArchivePath(absDest, header.Name)
		if err != nil {
			return err
		}
		if cleanRel == "." {
			continue
		}
		if header.Typeflag == tar.TypeSymlink {
			alias, err := validateDeferredLibAlias(absDest, cleanRel, targetPath, header.Linkname, allowLibAlias)
			if err != nil {
				return err
			}
			aliases = append(aliases, alias)
			continue
		}
		written, err := extractTarEntry(absDest, targetPath, tarReader, header, e.maxBytes()-totalBytes)
		if err != nil {
			return err
		}
		totalBytes += written
	}

	return materializeDeferredLibAliases(absDest, aliases, &totalBytes, e.maxBytes())
}

func extractTarEntry(absDest, targetPath string, reader io.Reader, header *tar.Header, remaining int64) (int64, error) {
	switch header.Typeflag {
	case tar.TypeDir:
		return 0, makeConfinedDir(absDest, targetPath)
	case tar.TypeReg:
		if header.Size < 0 || header.Size > remaining {
			return 0, fmt.Errorf("archive entry %q exceeds the remaining extraction size (%d bytes)", header.Name, remaining)
		}
		return writeConfinedFile(absDest, targetPath, reader, header.Size, sanitizeArchiveFileMode(header.FileInfo().Mode()))
	default:
		return 0, fmt.Errorf("archive entry %q has forbidden tar type %d", header.Name, header.Typeflag)
	}
}

func makeConfinedDir(absDest, targetPath string) error {
	if err := ensureNoSymlinkParents(absDest, targetPath); err != nil {
		return err
	}
	return os.MkdirAll(targetPath, 0o700)
}

func validateDeferredLibAlias(absDest, cleanRel, targetPath, linkName string, allowLibAlias bool) (deferredLibAlias, error) {
	if !allowLibAlias {
		return deferredLibAlias{}, fmt.Errorf("archive entry %q is a symlink (disallowed)", cleanRel)
	}
	if !strings.HasPrefix(cleanRel, "lib/") || strings.Contains(linkName, "/") || strings.Contains(linkName, `\`) {
		return deferredLibAlias{}, fmt.Errorf("archive symlink %q -> %q is outside confined lib/ aliases", cleanRel, linkName)
	}
	if linkName == "" || linkName == "." || linkName == ".." || strings.ContainsRune(linkName, 0) {
		return deferredLibAlias{}, fmt.Errorf("archive symlink %q has invalid target %q", cleanRel, linkName)
	}
	resolved := filepath.Join(filepath.Dir(targetPath), linkName)
	if !isStrictlyInside(absDest, resolved) {
		return deferredLibAlias{}, fmt.Errorf("archive symlink %q escapes destination", cleanRel)
	}
	return deferredLibAlias{aliasPath: targetPath, targetPath: resolved}, nil
}

func resolveLibAlias(alias deferredLibAlias, targets map[string]string) (string, error) {
	resolved := alias.targetPath
	for range maxLibAliasDepth {
		next, isAlias := targets[resolved]
		if !isAlias {
			return resolved, nil
		}
		resolved = next
	}
	return "", fmt.Errorf("archive lib alias %s is cyclic or exceeds %d hops", filepath.Base(alias.aliasPath), maxLibAliasDepth)
}

func materializeDeferredLibAliases(absDest string, aliases []deferredLibAlias, totalBytes *int64, maxBytes int64) error {
	targets := make(map[string]string, len(aliases))
	for _, alias := range aliases {
		targets[alias.aliasPath] = alias.targetPath
	}
	for _, alias := range aliases {
		sourcePath, err := resolveLibAlias(alias, targets)
		if err != nil {
			return err
		}
		if !isStrictlyInside(absDest, sourcePath) {
			return fmt.Errorf("archive lib alias %s escapes destination", filepath.Base(alias.aliasPath))
		}
		info, err := os.Lstat(sourcePath)
		if err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("archive lib alias %s targets missing or non-regular file %s", filepath.Base(alias.aliasPath), filepath.Base(sourcePath))
		}
		if *totalBytes+info.Size() > maxBytes {
			return fmt.Errorf("archive exceeds maximum extracted size (%d bytes)", maxBytes)
		}
		srcFile, err := os.Open(sourcePath)
		if err != nil {
			return err
		}
		written, writeErr := writeConfinedFile(absDest, alias.aliasPath, srcFile, info.Size(), sanitizeArchiveFileMode(info.Mode()))
		closeErr := srcFile.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
		*totalBytes += written
	}
	return nil
}

func (e ArchiveExtractor) extractZip(archivePath, absDest string) error {
	zipReader, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("open zip %s: %w", archivePath, err)
	}
	defer func() { _ = zipReader.Close() }()

	if len(zipReader.File) > e.maxEntries() {
		return fmt.Errorf("archive exceeds maximum entry count (%d)", e.maxEntries())
	}
	var totalBytes int64
	for _, entry := range zipReader.File {
		written, err := extractZipEntry(absDest, entry, e.maxBytes()-totalBytes)
		if err != nil {
			return err
		}
		totalBytes += written
	}
	return nil
}

func extractZipEntry(absDest string, entry *zip.File, remaining int64) (int64, error) {
	mode := entry.Mode()
	if mode&os.ModeSymlink != 0 {
		return 0, fmt.Errorf("zip entry %q is a symlink (disallowed)", entry.Name)
	}
	if mode&(os.ModeDevice|os.ModeNamedPipe|os.ModeSocket|os.ModeCharDevice) != 0 {
		return 0, fmt.Errorf("zip entry %q has forbidden special file mode", entry.Name)
	}
	cleanRel, targetPath, err := confineArchivePath(absDest, entry.Name)
	if err != nil {
		return 0, err
	}
	if cleanRel == "." {
		return 0, nil
	}
	if entry.FileInfo().IsDir() {
		return 0, makeConfinedDir(absDest, targetPath)
	}
	reader, err := entry.Open()
	if err != nil {
		return 0, err
	}
	written, writeErr := writeConfinedFile(absDest, targetPath, reader, remaining, sanitizeArchiveFileMode(mode))
	closeErr := reader.Close()
	if writeErr != nil {
		return 0, writeErr
	}
	return written, closeErr
}

func confineArchivePath(absDest, rawName string) (string, string, error) {
	if rawName == "" || strings.ContainsRune(rawName, 0) {
		return "", "", fmt.Errorf("archive entry has invalid empty or NUL path")
	}
	if strings.Contains(rawName, `\`) {
		return "", "", fmt.Errorf("archive entry %q contains disallowed backslash", rawName)
	}
	if strings.HasPrefix(rawName, "/") || strings.Contains(rawName, ":") {
		return "", "", fmt.Errorf("archive entry %q has disallowed absolute or drive path", rawName)
	}
	for _, seg := range strings.Split(rawName, "/") {
		if seg == ".." {
			return "", "", fmt.Errorf("archive entry %q escapes destination via '..'", rawName)
		}
	}
	cleaned := path.Clean(rawName)
	if cleaned == "." {
		return ".", absDest, nil
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", "", fmt.Errorf("archive entry %q escapes destination", rawName)
	}
	target := filepath.Join(absDest, filepath.FromSlash(cleaned))
	if !isStrictlyInside(absDest, target) {
		return "", "", fmt.Errorf("archive entry %q escapes destination", rawName)
	}
	return cleaned, target, nil
}

func isStrictlyInside(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == "." || rel == ".." || filepath.IsAbs(rel) {
		return false
	}
	if strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return strings.HasPrefix(filepath.Clean(target), filepath.Clean(root)+string(os.PathSeparator))
}

func ensureNoSymlinkParents(absDest, targetPath string) error {
	rel, err := filepath.Rel(absDest, targetPath)
	if err != nil {
		return err
	}
	parts := strings.Split(rel, string(filepath.Separator))
	current := absDest
	for _, part := range parts {
		if part == "" || part == "." {
			continue
		}
		current = filepath.Join(current, part)
		info, err := os.Lstat(current)
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing extraction through symlink %s", current)
		}
	}
	return nil
}

func sanitizeArchiveFileMode(mode os.FileMode) os.FileMode {
	if mode.Perm()&0o100 != 0 {
		return 0o700
	}
	return 0o600
}

func writeConfinedFile(absDest, targetPath string, reader io.Reader, limitBytes int64, fileMode os.FileMode) (int64, error) {
	if err := ensureNoSymlinkParents(absDest, targetPath); err != nil {
		return 0, err
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return 0, err
	}
	if info, err := os.Lstat(targetPath); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return 0, fmt.Errorf("refusing overwrite of symlink %s", targetPath)
		}
	}
	outFile, err := os.OpenFile(targetPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, fileMode)
	if err != nil {
		return 0, err
	}
	written, copyErr := io.Copy(outFile, io.LimitReader(reader, limitBytes+1))
	closeErr := outFile.Close()
	if copyErr != nil {
		_ = os.Remove(targetPath)
		return 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(targetPath)
		return 0, closeErr
	}
	if written > limitBytes {
		_ = os.Remove(targetPath)
		return 0, fmt.Errorf("archive entry %s exceeds size limit", filepath.Base(targetPath))
	}
	if err := os.Chmod(targetPath, fileMode); err != nil {
		return 0, err
	}
	return written, nil
}
