package graphhttp

import (
	"errors"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"

	codequery "github.com/winezer0/codeindex/tools/queryserv"
	"github.com/winezer0/codeindex/tools/toolscontract"
	"github.com/winezer0/parser/basetypes"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
)

const fileQueryLimit = 100000

const unknownLanguageFilter = "__unknown__"

const sourceContextLimit = 80

const sourceLineLimit = 10000000

const (
	sourceParametersMessage = "file and a positive line are required"
	sourcePathMessage       = "source file must be inside the active project"
	sourceMissingMessage    = "source file was not found"
	sourceReadMessage       = "source file could not be read"
	sourceRangeMessage      = "requested source line is outside the file"
)

const importIndexUnavailableMessage = "import binding index is unavailable; rebuild the project index"

type sourceResponse struct {
	Path       string       `json:"path"`
	TargetLine int          `json:"target_line"`
	StartLine  int          `json:"start_line"`
	EndLine    int          `json:"end_line"`
	Lines      []sourceLine `json:"lines"`
}

type sourceLine struct {
	Number int    `json:"number"`
	Text   string `json:"text"`
	Target bool   `json:"target"`
}

type fileListResponse struct {
	SnapshotIdentity string        `json:"snapshot_identity"`
	Files            []FileSummary `json:"files"`
	Total            int           `json:"total"`
	Page             int           `json:"page"`
	PageSize         int           `json:"page_size"`
	TotalPages       int           `json:"total_pages"`
	TotalSize        int64         `json:"total_size"`
	Truncated        bool          `json:"truncated"`
	Languages        []string      `json:"languages"`
}

// FileSummary describes one file in the paginated graph catalog.
type FileSummary struct {
	Path        string `json:"path"`
	Language    string `json:"language"`
	WorkspaceID string `json:"workspace_id"`
	RepoPrefix  string `json:"repo_prefix"`
	ProjectID   string `json:"project_id"`
	ScopeID     string `json:"scope_id"`
	NodeCount   int    `json:"node_count"`
	Size        int64  `json:"size"`
}

// fileList serves a filtered and paginated file summary.
func (s *handler) fileList(w http.ResponseWriter, r *http.Request) {
	if !s.state.Metadata().Open {
		httpapi.WriteError(w, http.StatusConflict, httpapi.ErrProjectNotLoaded)
		return
	}
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	var allFiles []FileSummary
	var truncated bool
	var identity string
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		identity, err = service.SnapshotIdentity(queryContext)
		if err != nil {
			return err
		}
		request := toolscontract.NodeCatalogRequest{CatalogScope: requestCatalogScope(r),
			CatalogPage: toolscontract.CatalogPage{ExpectedSnapshotIdentity: identity}, Kinds: []basetypes.NodeKind{basetypes.KindFile}}
		fileNodes, fileTruncated, err := collectCodeIndexNodes(queryContext, service, request, fileQueryLimit)
		if err != nil {
			return err
		}
		request.Kinds = nil
		nodes, nodesTruncated, err := collectCodeIndexNodes(queryContext, service, request, fileQueryLimit)
		if err != nil {
			return err
		}
		truncated = fileTruncated || nodesTruncated
		// The workspace read lock remains held throughout this borrowed service callback.
		allFiles = summarizeFiles(connection.Root, fileNodes, nodes)
		return nil
	})
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	files := filterFiles(allFiles, r.URL.Query().Get("q"), r.URL.Query().Get("language"))
	sortFiles(files, r.URL.Query().Get("sort"), r.URL.Query().Get("order"))
	page, pageSize := pageParams(r)
	total := len(files)
	start := min((page-1)*pageSize, total)
	end := min(start+pageSize, total)
	var totalSize int64
	languageSet := map[string]bool{}
	for _, file := range filterFiles(allFiles, r.URL.Query().Get("q"), "") {
		totalSize += file.Size
		languageSet[fileLanguageOption(file.Language)] = true
	}
	languages := make([]string, 0, len(languageSet))
	for language := range languageSet {
		languages = append(languages, language)
	}
	sort.Strings(languages)
	httpapi.WriteJSON(w, http.StatusOK, fileListResponse{
		SnapshotIdentity: identity,
		Files:            files[start:end], Total: total, Page: page, PageSize: pageSize,
		TotalPages: max(1, (total+pageSize-1)/pageSize), TotalSize: totalSize,
		Truncated: truncated, Languages: languages,
	})
}

// fileLanguageOption returns the API value used for a file language option.
func fileLanguageOption(language string) string {
	if language == "" {
		return unknownLanguageFilter
	}
	return language
}

// sourceFile returns a bounded source excerpt around a requested line.
func (s *handler) sourceFile(w http.ResponseWriter, r *http.Request) {
	root := s.state.Metadata().Root
	if root == "" {
		httpapi.WriteError(w, http.StatusConflict, httpapi.ErrProjectNotLoaded)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("file"))
	line, err := strconv.Atoi(r.URL.Query().Get("line"))
	if name == "" || err != nil || line < 1 || line > sourceLineLimit {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New(sourceParametersMessage))
		return
	}
	if httpapi.ProjectGraphPath(root, name) == "" {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New(sourcePathMessage))
		return
	}
	contextLines := httpapi.QueryInt(r, "context", 3, 0, sourceContextLimit)
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	var source toolscontract.ReadFileResult
	err = s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		var err error
		source, err = service.ReadFile(queryContext, toolscontract.ReadFileRequest{FilePath: name, StartLine: line, EndLine: line, Context: contextLines})
		return err
	})
	if err != nil {
		writeSourceReadError(w, err)
		return
	}
	lines := sourceDisplayLines(source, line)
	if len(lines) == 0 || line > lines[len(lines)-1].Number {
		httpapi.WriteError(w, http.StatusRequestedRangeNotSatisfiable, errors.New(sourceRangeMessage))
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, sourceResponse{Path: source.FilePath, TargetLine: line, StartLine: source.StartLine, EndLine: lines[len(lines)-1].Number, Lines: lines})
}

// sourceDisplayLines keeps the HTTP physical-line presentation without rereading source bytes.
func sourceDisplayLines(source toolscontract.ReadFileResult, target int) []sourceLine {
	if source.EndLine < source.StartLine {
		return nil
	}
	text := strings.Split(source.Content, "\n")
	if source.EndLine == source.TotalLines && text[len(text)-1] == "" {
		text = text[:len(text)-1]
	}
	lines := make([]sourceLine, 0, len(text))
	for index, value := range text {
		number := source.StartLine + index
		lines = append(lines, sourceLine{Number: number, Text: strings.TrimSuffix(value, "\r"), Target: number == target})
	}
	return lines
}

// writeSourceReadError maps public owner and file failures to the existing HTTP boundary.
func writeSourceReadError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, toolscontract.ErrCapabilityUnavailable), errors.Is(err, codequery.ErrSessionClosed):
		httpapi.WriteError(w, http.StatusServiceUnavailable, err)
	case os.IsNotExist(err):
		httpapi.WriteError(w, http.StatusNotFound, errors.New(sourceMissingMessage))
	default:
		httpapi.WriteError(w, http.StatusUnprocessableEntity, errors.New(sourceReadMessage))
	}
}

// importBindings returns source-ordered import facts for one project file.
func (s *handler) importBindings(w http.ResponseWriter, r *http.Request) {
	view := s.state.Metadata()
	root := view.Root
	if !view.Open {
		httpapi.WriteError(w, http.StatusConflict, httpapi.ErrProjectNotLoaded)
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("file"))
	name = httpapi.ProjectGraphPath(root, name)
	if name == "" {
		httpapi.WriteError(w, http.StatusBadRequest, errors.New("source file must be inside the active project"))
		return
	}
	queryContext, cancel := httpapi.BoundedQueryContext(r)
	defer cancel()
	requestScope := httpapi.Scope(r)
	var bindings []toolscontract.ImportBinding
	err := s.state.WithConnectionService(queryContext, func(service *codequery.Service, connection workspace.ProjectView) error {
		result, err := service.QueryImportBindings(queryContext, toolscontract.ImportBindingQuery{
			FilePath: name, WorkspaceID: requestScope.WorkspaceID,
			RepoPrefix: requestScope.RepoPrefix, ProjectID: requestScope.ProjectID, ScopeID: requestScope.ScopeID,
		})
		bindings = result.Bindings
		return err
	})
	if errors.Is(err, toolscontract.ErrCapabilityUnavailable) {
		httpapi.WriteError(w, http.StatusConflict, errors.New(importIndexUnavailableMessage))
		return
	}
	if err != nil {
		httpapi.WriteError(w, http.StatusInternalServerError, err)
		return
	}
	httpapi.WriteJSON(w, http.StatusOK, bindings)
}

// summarizeFiles aggregates graph nodes into file-level metrics.
func summarizeFiles(root string, fileNodes, nodes []toolscontract.NodeInfo) []FileSummary {
	byPath := make(map[string]*FileSummary)
	for _, node := range fileNodes {
		if node.FilePath == "" {
			continue
		}
		key := fileScopeKey(node)
		item := byPath[key]
		if item == nil {
			item = &FileSummary{
				Path: basetypes.NormalizePhysicalPath(node.FilePath), Language: node.Language,
				WorkspaceID: node.WorkspaceID, RepoPrefix: node.RepoPrefix,
				ProjectID: node.ProjectID, ScopeID: node.ScopeID,
			}
			if info, err := os.Stat(httpapi.ProjectFile(root, node.FilePath)); err == nil {
				item.Size = info.Size()
			}
			byPath[key] = item
		}
	}
	for _, node := range nodes {
		if item := byPath[fileScopeKey(node)]; item != nil {
			item.NodeCount++
		}
	}
	result := make([]FileSummary, 0, len(byPath))
	for _, item := range byPath {
		result = append(result, *item)
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].Path != result[j].Path {
			return result[i].Path < result[j].Path
		}
		return result[i].ScopeID < result[j].ScopeID
	})
	return result
}

// fileScopeKey identifies a file occurrence inside one graph project scope.
func fileScopeKey(node toolscontract.NodeInfo) string {
	return strings.Join([]string{node.WorkspaceID, node.RepoPrefix, node.ProjectID, node.ScopeID, basetypes.NormalizePhysicalPath(node.FilePath)}, "\x00")
}

// filterFiles applies path and language filters before pagination.
func filterFiles(files []FileSummary, query, language string) []FileSummary {
	query = strings.ToLower(strings.TrimSpace(query))
	languages := make([]string, 0)
	for _, value := range strings.Split(language, ",") {
		if value = strings.ToLower(strings.TrimSpace(value)); value != "" {
			languages = append(languages, value)
		}
	}
	result := files[:0]
	for _, file := range files {
		if query != "" && !strings.Contains(strings.ToLower(file.Path), query) {
			continue
		}
		if len(languages) > 0 && !fileMatchesLanguage(file.Language, languages) {
			continue
		}
		result = append(result, file)
	}
	return result
}

func fileMatchesLanguage(language string, filters []string) bool {
	for _, filter := range filters {
		if filter == unknownLanguageFilter && language == "" || filter != unknownLanguageFilter && strings.EqualFold(language, filter) {
			return true
		}
	}
	return false
}

// sortFiles applies the requested stable file ordering.
func sortFiles(files []FileSummary, field, order string) {
	less := func(left, right FileSummary) bool {
		switch field {
		case "language":
			return left.Language < right.Language
		case "size":
			return left.Size < right.Size
		case "symbols":
			return left.NodeCount < right.NodeCount
		default:
			return left.Path < right.Path
		}
	}
	sort.SliceStable(files, func(i, j int) bool {
		if order == "desc" {
			return less(files[j], files[i])
		}
		return less(files[i], files[j])
	})
}

// pageParams normalizes bounded pagination parameters.
func pageParams(r *http.Request) (int, int) {
	page := httpapi.QueryInt(r, "page", 1, 1, 100000)
	pageSize := httpapi.QueryInt(r, "pageSize", 25, 1, 500)
	return page, pageSize
}
