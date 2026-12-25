package main

import (
	"context"
	"fmt"
	"net/http"
	urlpkg "net/url"
	"time"

	"github.com/winezer0/codeindex/cmd/codeindexui/internal/httpapi"
	"github.com/winezer0/codeindex/cmd/codeindexui/internal/workspace"
	"github.com/winezer0/codeindex/graph/graphquery/chaindedup"
	"github.com/winezer0/codeindex/projectindex"
	"github.com/winezer0/codeindex/ruleengine/catalog"
	"github.com/winezer0/codeindex/ruleengine/engine"
	"github.com/winezer0/codeindex/ruleengine/extractor"
	"github.com/winezer0/codeindex/ruleengine/rulehttp"
	"github.com/winezer0/codeindex/ruleengine/scanconfig"
)

// ruleWorkbenchHandler retains background validation ownership with the HTTP host.
type ruleWorkbenchHandler struct {
	http.Handler
	rules rulehttp.Lifecycle
}

// registerRuleScan binds deterministic scanning to the existing project query owner.
func registerRuleScan(mux *http.ServeMux, state *workspace.State, catalog *catalog.Catalog, settings scanconfig.RuleConfig) {
	mux.HandleFunc("GET /api/security/evidence/symbol/{id}", func(w http.ResponseWriter, r *http.Request) {
		clone := r.Clone(r.Context())
		url := *r.URL
		url.Path = "/api/codegraph/symbol/" + r.PathValue("id")
		url.RawPath = "/api/codegraph/symbol/" + urlpkg.PathEscape(r.PathValue("id"))
		clone.URL = &url
		mux.ServeHTTP(w, clone)
	})
	mux.HandleFunc("GET /api/security/evidence/source", func(w http.ResponseWriter, r *http.Request) {
		clone := r.Clone(r.Context())
		url := *r.URL
		url.Path = "/api/codegraph/source"
		clone.URL = &url
		mux.ServeHTTP(w, clone)
	})
	mux.HandleFunc("POST /api/security/scan", func(w http.ResponseWriter, r *http.Request) {
		var input struct {
			RuleIDs         []string               `json:"rule_ids"`
			QueryDedup      chaindedup.QueryScheme `json:"query_dedup"`
			QueryDedupSteps []chaindedup.Step      `json:"query_dedup_steps,omitzero"`
		}
		if r.ContentLength != 0 {
			if err := httpapi.DecodeJSONBody(w, r, &input); err != nil {
				httpapi.WriteError(w, 400, err)
				return
			}
		}
		rules, err := catalog.Load()
		if err != nil {
			httpapi.WriteError(w, 400, err)
			return
		}
		rules, err = rules.SelectIDs(input.RuleIDs)
		if err != nil {
			httpapi.WriteError(w, http.StatusBadRequest, err)
			return
		}
		if len(rules.Rules) == 0 {
			httpapi.WriteError(w, 400, fmt.Errorf("no executable rules selected"))
			return
		}
		_, ok := state.ActiveProjectRoot()
		if !ok {
			httpapi.WriteError(w, 409, fmt.Errorf("open an indexed project before scanning"))
			return
		}
		err = state.WithPreparedConnection(r.Context(), func(index *projectindex.PreparedIndex, connection workspace.ProjectView) error {
			root := connection.Root
			config := engine.NewEngineConfig()
			config.SourceRoot = root
			config.Extractor = extractor.NewFileExtractor(root, extractor.DefaultOptions())
			config.QueryDedup, config.QueryDedupSteps = input.QueryDedup, input.QueryDedupSteps
			if settings.Concurrency > 0 {
				config.RuleWorkers = settings.Concurrency
				config.RegexFileWorkers = settings.Concurrency
			}
			ctx := r.Context()
			if settings.Timeout > 0 {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, time.Duration(settings.Timeout))
				defer cancel()
			}
			scanner := engine.New(engine.Resources{Session: index.Queries}, rules, config)
			frozen, err := scanner.BuildRepositoryPlan(ctx, input.RuleIDs...)
			if err != nil {
				return err
			}
			result, scanErr := scanner.ExecutePlan(ctx, frozen)
			response := rulehttp.ScanResponse(rules, result, scanErr)
			response["report"].(map[string]any)["metadata"] = map[string]any{
				"completed_at":       time.Now().UTC().Format(time.RFC3339Nano),
				"include_test_files": connection.IncludeTestFiles,
			}
			response["plan"] = frozen
			httpapi.WriteJSON(w, http.StatusOK, response)
			return nil
		})
		if err != nil {
			httpapi.WriteError(w, 409, err)
		}
	})
}
