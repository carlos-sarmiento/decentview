package store

import (
	"context"
	"time"
)

// Upload outcomes.
const (
	UploadImported  = "imported"
	UploadDuplicate = "duplicate"
	UploadRejected  = "rejected" // unparseable payload
	UploadError     = "error"    // internal failure
)

const uploadsSchema = `
CREATE TABLE IF NOT EXISTS uploads (
	id           INTEGER PRIMARY KEY,
	received_at  INTEGER NOT NULL,
	content_hash TEXT NOT NULL,
	size_bytes   INTEGER NOT NULL,
	outcome      TEXT NOT NULL,
	detail       TEXT NOT NULL DEFAULT '',
	shot_id      INTEGER
);
CREATE INDEX IF NOT EXISTS idx_uploads_received ON uploads(received_at DESC);
`

// UploadRecord is one received upload attempt — the audit trail that
// answers "did my machine's shot arrive, and what happened to it?"
// independent of container logs.
type UploadRecord struct {
	ID         int64  `json:"id"`
	ReceivedAt int64  `json:"received_at"`
	SizeBytes  int64  `json:"size_bytes"`
	Outcome    string `json:"outcome"`
	Detail     string `json:"detail,omitempty"`
	ShotID     *int64 `json:"shot_id,omitempty"`
}

// RecordUpload appends to the upload audit trail. Failures are returned
// but callers should treat them as non-fatal: the audit trail must never
// break ingestion.
func (s *Store) RecordUpload(ctx context.Context, hash string, size int64, outcome, detail string, shotID *int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO uploads (received_at, content_hash, size_bytes, outcome, detail, shot_id)
		VALUES (?,?,?,?,?,?)`,
		time.Now().Unix(), hash, size, outcome, detail, shotID)
	return err
}

// ListUploads returns the most recent upload attempts, newest first.
func (s *Store) ListUploads(ctx context.Context, limit int) ([]UploadRecord, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, received_at, size_bytes, outcome, detail, shot_id
		FROM uploads ORDER BY received_at DESC, id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UploadRecord{}
	for rows.Next() {
		var r UploadRecord
		if err := rows.Scan(&r.ID, &r.ReceivedAt, &r.SizeBytes, &r.Outcome, &r.Detail, &r.ShotID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}
