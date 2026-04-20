package counter

import (
	"net/http"

	"github.com/labstack/echo/v4"
)

// API exposes counter reads over HTTP.
type API struct {
	store *Store
}

func NewAPI(store *Store) *API {
	return &API{store: store}
}

func (api *API) RegisterRoutes(e *echo.Echo) {
	e.GET("/api/counters", api.ListCounters)
}

// ListCounters handles GET /api/counters
func (api *API) ListCounters(c echo.Context) error {
	counters, err := api.store.GetAll()
	if err != nil {
		return c.JSON(http.StatusInternalServerError, map[string]string{"error": err.Error()})
	}
	if counters == nil {
		counters = []Counter{}
	}
	return c.JSON(http.StatusOK, counters)
}
