package server

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

type mockDB struct{}

func (m *mockDB) Health() map[string]string { return map[string]string{"status": "up"} }
func (m *mockDB) Close() error              { return nil }
func (m *mockDB) DB() *sql.DB               { return nil }

func TestHealthHandler(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	resp := httptest.NewRecorder()
	c := e.NewContext(req, resp)

	s := &Server{
		db: &mockDB{},
	}

	// Assertions
	if err := s.healthHandler(c); err != nil {
		t.Errorf("healthHandler() error = %v", err)
		return
	}

	if resp.Code != http.StatusOK {
		t.Errorf("healthHandler() wrong status code = %v", resp.Code)
		return
	}

	var actual map[string]string
	if err := json.NewDecoder(resp.Body).Decode(&actual); err != nil {
		t.Errorf("healthHandler() error decoding response body: %v", err)
		return
	}

	if actual["status"] != "up" {
		t.Errorf("healthHandler() expected status 'up', got %v", actual["status"])
	}
}
