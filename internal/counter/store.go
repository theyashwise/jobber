package counter

import (
	"database/sql"
	"time"
)

// Counter is a simple named integer counter persisted in SQLite.
type Counter struct {
	Name      string    `json:"name"`
	Value     int64     `json:"value"`
	UpdatedAt time.Time `json:"updated_at"`
}

// Store manages the counters table.
type Store struct {
	db *sql.DB
}

func NewStore(db *sql.DB) (*Store, error) {
	s := &Store{db: db}
	_, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS counters (
			name       TEXT    PRIMARY KEY,
			value      INTEGER NOT NULL DEFAULT 0,
			updated_at DATETIME NOT NULL
		)
	`)
	return s, err
}

// Increment adds `by` to counter `name`, creating it if it doesn't exist.
// Uses SQLite's UPSERT (ON CONFLICT DO UPDATE) for an atomic increment.
func (s *Store) Increment(name string, by int64) error {
	now := time.Now().UTC()
	_, err := s.db.Exec(`
		INSERT INTO counters (name, value, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(name) DO UPDATE SET value = value + ?, updated_at = ?
	`, name, by, now, by, now)
	return err
}

// GetAll returns every counter, sorted alphabetically.
func (s *Store) GetAll() ([]Counter, error) {
	rows, err := s.db.Query(
		`SELECT name, value, updated_at FROM counters ORDER BY name`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []Counter
	for rows.Next() {
		var c Counter
		if err := rows.Scan(&c.Name, &c.Value, &c.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
