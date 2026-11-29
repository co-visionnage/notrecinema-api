package imports

import (
	"context"
	"net/http"
	"strings"
	"sync"

	"notrecinema/api/internal/platform/apperror"
	"notrecinema/api/internal/platform/ratelimit"
	"notrecinema/api/internal/platform/response"
	"notrecinema/api/internal/postgres"
	"notrecinema/api/internal/telemetry"
)

const (
	rateLimitMaxAttempts  = 20
	rateLimitWindowSecond = 600
)

type Service struct {
	db              *postgres.Pool
	httpClient      *http.Client
	kinopoiskAPIKey string
	omdbAPIKey      string
}

func NewService(db *postgres.Pool, kinopoiskAPIKey, omdbAPIKey string) *Service {
	return &Service{
		db:              db,
		httpClient:      telemetry.InstrumentedClient(),
		kinopoiskAPIKey: kinopoiskAPIKey,
		omdbAPIKey:      omdbAPIKey,
	}
}

// Search — прямой перенос GET /api/import/search: параллельно опрашивает
// Kinopoisk и OMDb, конкатенирует результаты (Kinopoisk первым).
func (s *Service) Search(ctx context.Context, query string) ([]ImportedSeries, error) {
	var kinopoiskResults, omdbResults []ImportedSeries
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		kinopoiskResults, _ = s.searchKinopoisk(ctx, query)
	}()
	go func() {
		defer wg.Done()
		omdbResults, _ = s.searchOmdb(ctx, query)
	}()
	wg.Wait()

	results := make([]ImportedSeries, 0, len(kinopoiskResults)+len(omdbResults))
	results = append(results, kinopoiskResults...)
	results = append(results, omdbResults...)
	return results, nil
}

func (s *Service) checkRateLimit(ctx context.Context, bucketKey string) (bool, error) {
	return ratelimit.Check(ctx, s.db, bucketKey, rateLimitMaxAttempts, rateLimitWindowSecond)
}

func clientIP(r *http.Request) string {
	if realIP := strings.TrimSpace(r.Header.Get("X-Real-Ip")); realIP != "" {
		return realIP
	}
	if forwardedFor := r.Header.Get("X-Forwarded-For"); forwardedFor != "" {
		hops := strings.Split(forwardedFor, ",")
		return strings.TrimSpace(hops[len(hops)-1])
	}
	return "unknown"
}

func RegisterRoutes(mux *http.ServeMux, svc *Service) {
	mux.HandleFunc("GET /api/v1/import/search", func(w http.ResponseWriter, r *http.Request) {
		allowed, err := svc.checkRateLimit(r.Context(), "import:ip:"+clientIP(r))
		if err != nil {
			response.Error(w, apperror.Internal("failed to check rate limit", err))
			return
		}
		if !allowed {
			response.Error(w, apperror.RateLimited("слишком много запросов на импорт. Попробуйте позже"))
			return
		}

		query := strings.TrimSpace(r.URL.Query().Get("query"))
		if query == "" {
			response.Error(w, apperror.Invalid("query is required"))
			return
		}
		if svc.kinopoiskAPIKey == "" && svc.omdbAPIKey == "" {
			response.JSON(w, http.StatusNotImplemented, map[string]string{"error": "импорт не настроен: нет KINOPOISK_API_KEY или OMDB_API_KEY"})
			return
		}

		results, err := svc.Search(r.Context(), query)
		if err != nil {
			response.Error(w, apperror.Internal("failed to search", err))
			return
		}
		response.JSON(w, http.StatusOK, map[string]any{"results": results})
	})

}
