package postertelemetry

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"notrecinema/api/internal/auth"
	"notrecinema/api/internal/platform/apperror"
	"notrecinema/api/internal/platform/ratelimit"
	"notrecinema/api/internal/platform/response"
)

type Report struct {
	Provider string `json:"provider"`
	Loaded   int    `json:"loaded"`
	Failed   int    `json:"failed"`
}

func validReports(reports []Report) bool {
	if len(reports) == 0 || len(reports) > 6 {
		return false
	}
	seen := map[string]bool{}
	total := 0
	for _, report := range reports {
		switch report.Provider {
		case "storage", "kinopoisk", "tmdb", "omdb", "local", "other":
		default:
			return false
		}
		if seen[report.Provider] || report.Loaded < 0 || report.Failed < 0 || report.Loaded > 500 || report.Failed > 500 || report.Loaded+report.Failed == 0 {
			return false
		}
		seen[report.Provider] = true
		total += report.Loaded + report.Failed
	}
	return total <= 500
}

func RegisterRoutes(mux *http.ServeMux, db ratelimit.Querier, metric *prometheus.CounterVec) {
	mux.HandleFunc("POST /api/v1/telemetry/posters", func(w http.ResponseWriter, r *http.Request) {
		user := auth.UserFromContext(r.Context())
		var reports []Report
		decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&reports); err != nil || !validReports(reports) {
			response.Error(w, apperror.Invalid("invalid poster report"))
			return
		}
		var extra any
		if decoder.Decode(&extra) != io.EOF {
			response.Error(w, apperror.Invalid("invalid poster report"))
			return
		}
		allowed, err := ratelimit.Check(r.Context(), db, "poster-telemetry:user:"+user.ID, 30, 60)
		if err != nil {
			response.Error(w, apperror.Internal("failed to check rate limit", err))
			return
		}
		if !allowed {
			response.Error(w, apperror.RateLimited("too many poster reports"))
			return
		}
		for _, report := range reports {
			metric.WithLabelValues(report.Provider, "loaded").Add(float64(report.Loaded))
			metric.WithLabelValues(report.Provider, "failed").Add(float64(report.Failed))
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
