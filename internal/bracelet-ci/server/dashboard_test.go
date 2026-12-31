package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gin-gonic/gin"
)

func serveDashboard(t *testing.T, frontend fstest.MapFS, path string) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)

	previous := EmbeddedFrontend
	EmbeddedFrontend = frontend
	t.Cleanup(func() { EmbeddedFrontend = previous })

	router := gin.New()
	router.NoRoute(dashboardHandler(http.NotFoundHandler()))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))
	return recorder
}

func TestDashboardHandlerServesEmbeddedIndex(t *testing.T) {
	frontend := fstest.MapFS{
		"index.html": &fstest.MapFile{Data: []byte("<html><body>bracelet dashboard</body></html>")},
	}

	recorder := serveDashboard(t, frontend, "/")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), "bracelet dashboard") {
		t.Fatalf("body did not come from the embedded index.html: %q", recorder.Body.String())
	}
}

func TestDashboardHandlerExplainsMissingDashboard(t *testing.T) {
	// A clone carries only the .gitkeep placeholder, so there is no index.html.
	frontend := fstest.MapFS{
		".gitkeep": &fstest.MapFile{},
	}

	recorder := serveDashboard(t, frontend, "/")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "built without the dashboard") {
		t.Fatalf("body does not explain the missing dashboard: %q", body)
	}
	if !strings.Contains(body, "make build") {
		t.Fatalf("body does not say how to build the dashboard: %q", body)
	}
}

func TestDashboardHandlerWithoutFrontendFS(t *testing.T) {
	gin.SetMode(gin.TestMode)

	previous := EmbeddedFrontend
	EmbeddedFrontend = nil
	t.Cleanup(func() { EmbeddedFrontend = previous })

	router := gin.New()
	router.NoRoute(dashboardHandler(http.NotFoundHandler()))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", recorder.Code, http.StatusOK)
	}
	if !strings.Contains(recorder.Body.String(), "built without the dashboard") {
		t.Fatalf("body does not explain the missing dashboard: %q", recorder.Body.String())
	}
}

func TestKeyspaceNotificationsEnabled(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"", false},
		{"Ex", true},
		{"gxE", true},
		{"KEA", true},
		{"E", false},
		{"x", false},
		{"Kx", false},
		{"A", false},
		{"Elg", false},
	}

	for _, test := range tests {
		if got := keyspaceNotificationsEnabled(test.value); got != test.want {
			t.Errorf("keyspaceNotificationsEnabled(%q) = %v, want %v", test.value, got, test.want)
		}
	}
}
