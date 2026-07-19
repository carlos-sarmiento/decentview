package store

import (
	"context"
	"database/sql"
	"errors"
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
	shot_id      INTEGER,
	payload      BLOB
);
CREATE INDEX IF NOT EXISTS idx_uploads_received ON uploads(received_at DESC);
`

// migrateUploads adds columns introduced after the table first shipped.
const uploadsMigration = `ALTER TABLE uploads ADD COLUMN payload BLOB`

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

// RecordUpload appends to the upload audit trail, including the raw
// payload so any attempt can be inspected or replayed later. Failures
// are returned but callers should treat them as non-fatal: the audit
// trail must never break ingestion.
func (s *Store) RecordUpload(ctx context.Context, hash string, payload []byte, outcome, detail string, shotID *int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO uploads (received_at, content_hash, size_bytes, outcome, detail, shot_id, payload)
		VALUES (?,?,?,?,?,?,?)`,
		time.Now().Unix(), hash, int64(len(payload)), outcome, detail, shotID, payload)
	return err
}

// UploadPayload returns the raw bytes of one recorded upload, or nil if
// the record does not exist (or predates payload capture).
func (s *Store) UploadPayload(ctx context.Context, id int64) ([]byte, error) {
	var payload []byte
	err := s.db.QueryRowContext(ctx,
		"SELECT payload FROM uploads WHERE id = ?", id).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return payload, nil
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
