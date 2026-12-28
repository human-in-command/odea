package typescript

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/evanw/esbuild/pkg/api"
)

const compilerOptions = `{"compilerOptions":{"verbatimModuleSyntax":true}}`

type servedFile struct {
	body []byte
	etag string
}

type strippedModule struct {
	modTime   time.Time
	size      int64
	code      servedFile
	sourceMap servedFile
}

type Server struct {
	root   http.Dir
	logger *slog.Logger

	mu      sync.Mutex
	modules map[string]strippedModule
}

func NewServer(dir string, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.Default()
	}
	return &Server{root: http.Dir(dir), logger: logger, modules: map[string]strippedModule{}}
}

func (s *Server) Serve(response http.ResponseWriter, request *http.Request, name string) bool {
	source, isMap := strings.CutSuffix(name, ".map")
	if !strings.HasSuffix(source, ".ts") {
		return false
	}
	module, err := s.module(source)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		s.logger.Error("typescript module not served", "file", source, "error", err)
		http.Error(response, "this screen module cannot be served", http.StatusInternalServerError)
		return true
	}
	served, contentType := module.code, "text/javascript; charset=utf-8"
	if isMap {
		served, contentType = module.sourceMap, "application/json; charset=utf-8"
	}
	response.Header().Set("Content-Type", contentType)
	response.Header().Set("ETag", served.etag)
	http.ServeContent(response, request, name, time.Time{}, bytes.NewReader(served.body))
	return true
}

func (s *Server) module(name string) (strippedModule, error) {
	file, err := s.root.Open(name)
	if err != nil {
		return strippedModule{}, fmt.Errorf("open module: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return strippedModule{}, fmt.Errorf("stat module: %w", err)
	}
	if info.IsDir() {
		return strippedModule{}, fs.ErrNotExist
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	cached, ok := s.modules[name]
	if ok && cached.size == info.Size() && cached.modTime.Equal(info.ModTime()) {
		return cached, nil
	}
	source, err := io.ReadAll(file)
	if err != nil {
		return strippedModule{}, fmt.Errorf("read module: %w", err)
	}
	module, err := stripTypes(path.Base(name), string(source))
	if err != nil {
		return strippedModule{}, err
	}
	module.modTime, module.size = info.ModTime(), info.Size()
	s.modules[name] = module
	return module, nil
}

func stripTypes(base, source string) (strippedModule, error) {
	result := api.Transform(source, api.TransformOptions{
		Loader:      api.LoaderTS,
		Target:      api.ESNext,
		Charset:     api.CharsetUTF8,
		Sourcemap:   api.SourceMapExternal,
		Sourcefile:  base,
		TsconfigRaw: compilerOptions,
		LogLevel:    api.LogLevelSilent,
	})
	if len(result.Errors) > 0 {
		first := result.Errors[0]
		line := 0
		if first.Location != nil {
			line = first.Location.Line
		}
		return strippedModule{}, fmt.Errorf("remove types, line %d: %s", line, first.Text)
	}
	code := append(result.Code, "//# sourceMappingURL="+base+".map\n"...)
	return strippedModule{code: newServedFile(code), sourceMap: newServedFile(result.Map)}, nil
}

func newServedFile(body []byte) servedFile {
	sum := sha256.Sum256(body)
	return servedFile{body: body, etag: `"` + hex.EncodeToString(sum[:16]) + `"`}
}
