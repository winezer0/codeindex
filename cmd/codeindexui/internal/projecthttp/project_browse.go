package projecthttp

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/filebrowser"
	"github.com/winezer0/codeindex/projectindex/indexpath"
)

const (
	projectBrowseEndpoint      = "/api/codegraph/project/browse"
	projectBrowseKindQuery     = "kind"
	projectBrowsePathQuery     = "path"
	projectBrowseKindDirectory = "directory"
	projectBrowseKindDatabase  = "database"
	projectBrowseKindFile      = "file"
	projectBrowseKindMessage   = "kind must be directory, database, or file"
)

func (s *handler) browseProjectPath(w http.ResponseWriter, r *http.Request) {
	kind := r.URL.Query().Get(projectBrowseKindQuery)
	options, ok := projectBrowseOptions(kind)
	if !ok {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New(projectBrowseKindMessage))
		return
	}
	path := projectBrowseStartPath(r.URL.Query().Get(projectBrowsePathQuery))
	listing, err := filebrowser.Browse(path, options)
	if err != nil {
		httpapi.WriteError(w, projectBrowseErrorStatus(err), err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, listing)
}

func projectBrowseOptions(kind string) (filebrowser.Options, bool) {
	options := filebrowser.Options{IncludeDirectories: true}
	switch kind {
	case projectBrowseKindDirectory:
		return options, true
	case projectBrowseKindDatabase:
		options.AllowedFileNames = []string{indexpath.DefaultFileName, indexpath.IncludeTestsFileName}
		return options, true
	case projectBrowseKindFile:
		options.IncludeFiles = true
		return options, true
	default:
		return filebrowser.Options{}, false
	}
}

func projectBrowseStartPath(path string) string {
	if path == "" {
		return path
	}
	if !isCodeIndexDatabasePath(path) {
		return path
	}
	info, err := os.Stat(path)
	if err == nil && !info.IsDir() {
		return filepath.Dir(path)
	}
	return path
}

func isCodeIndexDatabasePath(path string) bool {
	name := strings.ToLower(filepath.Base(path))
	return name == indexpath.DefaultFileName || name == indexpath.IncludeTestsFileName
}

func projectBrowseErrorStatus(err error) int {
	if errors.Is(err, filebrowser.ErrNotDirectory) || errors.Is(err, fs.ErrNotExist) {
		return http.StatusBadRequest
	}
	if errors.Is(err, fs.ErrPermission) {
		return http.StatusForbidden
	}
	return http.StatusInternalServerError
}
