package api

import (
	"net/http"

	"github.com/risubrevis/docs-library-mcp/internal/core"
)

// searchRequest binds the SPA playground and MCP-parity search call. Empty
// library_id searches every active library; a zero limit or max_chars falls
// back to the shared default budget policy, and a zero or missing offset
// keeps the unpaginated behavior (design D7).
type searchRequest struct {
	LibraryID string `json:"library_id"`
	Query     string `json:"query"`
	Limit     int    `json:"limit"`
	MaxChars  int    `json:"max_chars"`
	Offset    int    `json:"offset"`
}

// searchLimitsResponse publishes the D7 budget policy from the same shared
// core constants the MCP query_docs schema renders; the SPA playground adopts
// it in web/src/composables/useSearch.ts (sanitizeLimits).
type searchLimitsResponse struct {
	DefaultLimit int `json:"default_limit"`
	MaxLimit     int `json:"max_limit"`
	MaxChars     int `json:"max_chars"`
}

type searchResponse struct {
	Results    []searchResultResponse `json:"results"`
	TotalFound int                    `json:"total_found"`
	Truncated  bool                   `json:"truncated"`
	Markdown   string                 `json:"markdown"`
	Limits     searchLimitsResponse   `json:"limits"`
	// Offset echoes the applied (clamped) offset so clients can page by
	// advancing it; total_found stays the absolute match count.
	Offset int `json:"offset"`
}

type searchResultResponse struct {
	LibraryID   string  `json:"library_id"`
	LibraryName string  `json:"library_name"`
	SectionID   int64   `json:"section_id"`
	Breadcrumb  string  `json:"breadcrumb"`
	Title       string  `json:"title"`
	Content     string  `json:"content"`
	Score       float64 `json:"score"`
}

// handleSearch delegates to the SearchService so the SPA preview and MCP
// query_docs rank and budget identically (design D7).
func (h *Handler) handleSearch(w http.ResponseWriter, r *http.Request) {
	req := searchRequest{}
	if !decodeJSONBody(w, r, &req) {
		return
	}
	budgeted, err := h.search.SearchBudgeted(r.Context(), req.LibraryID, req.Query, core.BudgetOptions{
		Limit:    req.Limit,
		MaxChars: req.MaxChars,
		Offset:   req.Offset,
	})
	if err != nil {
		writeDomainError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, newSearchResponse(budgeted))
}

func newSearchResponse(budgeted *core.BudgetResult) searchResponse {
	results := make([]searchResultResponse, len(budgeted.Results))
	for i, result := range budgeted.Results {
		results[i] = searchResultResponse{
			LibraryID:   result.LibraryID,
			LibraryName: result.LibraryName,
			SectionID:   result.SectionID,
			Breadcrumb:  result.Breadcrumb,
			Title:       result.Title,
			Content:     result.Content,
			Score:       result.Score,
		}
	}
	return searchResponse{
		Results:    results,
		TotalFound: budgeted.TotalFound,
		Offset:     budgeted.Offset,
		Truncated:  budgeted.Truncated,
		Markdown:   budgeted.RenderedMarkdown,
		Limits: searchLimitsResponse{ // adopted by the SPA (useSearch.ts)
			DefaultLimit: core.DefaultSearchLimit,
			MaxLimit:     core.MaxSearchLimit,
			MaxChars:     core.DefaultSearchMaxChars,
		},
	}
}
