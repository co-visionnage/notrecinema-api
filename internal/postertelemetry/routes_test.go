package postertelemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"net/http"
	"net/http/httptest"
	"notrecinema/api/internal/auth"
	"strings"
	"testing"
)

func TestReportsRejectUnboundedLabelsAndCounts(t *testing.T) {
	for _, reports := range [][]Report{
		nil, {{Provider: "https://private.example/poster", Failed: 1}}, {{Provider: "tmdb", Failed: -1}}, {{Provider: "tmdb", Loaded: 501}}, {{Provider: "tmdb"}}, {{Provider: "tmdb", Loaded: 1}, {Provider: "tmdb", Failed: 1}}, {{Provider: "tmdb", Loaded: 400}, {Provider: "omdb", Failed: 200}},
	} {
		if validReports(reports) {
			t.Fatalf("accepted invalid reports: %#v", reports)
		}
	}
	if !validReports([]Report{{Provider: "kinopoisk", Loaded: 25, Failed: 1}, {Provider: "storage", Loaded: 1}}) {
		t.Fatal("rejected valid reports")
	}
}

func TestAnonymousReportsAreRefused(t *testing.T) {
	mux := http.NewServeMux()
	metric := prometheus.NewCounterVec(prometheus.CounterOpts{Name: "test_poster_loads_total"}, []string{"provider", "result"})
	RegisterRoutes(mux, nil, metric)
	response := httptest.NewRecorder()
	auth.NewService(nil, "session", "development").Middleware(mux).ServeHTTP(response, httptest.NewRequest(http.MethodPost, "/api/v1/telemetry/posters", strings.NewReader(`[{"provider":"tmdb","failed":1}]`)))
	if response.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d", response.Code)
	}
}
