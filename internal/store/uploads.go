package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/carlos-sarmiento/decentview/internal/parser"
)

// Upload outcomes.
const (
	UploadImported  = "imported"
	UploadDuplicate = "duplicate"
	UploadRejected  = "rejected" // unparseable payload
	UploadError     = "error"    // internal failure
)

// Retention for the upload audit trail. The shots table is the product
// and is never pruned; the audit trail only answers "did my machine's
// upload arrive, and what happened to it?", so it is kept short and
// bounded. Rejected, duplicate and failed uploads lose their payload
// fastest because anyone on the network can produce them.
const (
	// ImportedPayloadRetention is how long the payload of a successfully
	// imported upload is kept. The shot itself stays forever.
	ImportedPayloadRetention = 30 * 24 * time.Hour
	// OtherPayloadRetention applies to rejected, duplicate and error
	// uploads.
	OtherPayloadRetention = 7 * 24 * time.Hour
	// MaxPayloadBytes caps the total size of stored payloads; the oldest
	// are dropped first once it is exceeded.
	MaxPayloadBytes = 64 << 20
	// MaxUploadRecords caps the number of audit rows kept.
	MaxUploadRecords = 2000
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

// payloadsRedactedVersion is the PRAGMA user_version from which every
// stored payload has been through parser.RedactPayload.
const payloadsRedactedVersion = 1

// redactStoredPayloads rewrites payloads recorded before redaction
// existed, once, and marks the database so it never runs again.
func redactStoredPayloads(db *sql.DB) error {
	var version int
	if err := db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version >= payloadsRedactedVersion {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	rows, err := tx.Query("SELECT id, payload FROM uploads WHERE payload IS NOT NULL")
	if err != nil {
		return err
	}
	type rec struct {
		id      int64
		payload []byte
	}
	var recs []rec
	for rows.Next() {
		var r rec
		if err := rows.Scan(&r.id, &r.payload); err != nil {
			rows.Close()
			return err
		}
		recs = append(recs, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range recs {
		if _, err := tx.Exec("UPDATE uploads SET payload = ? WHERE id = ?", parser.RedactPayload(r.payload), r.id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", payloadsRedactedVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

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

// RecordUpload appends to the upload audit trail. The payload is stored
// with personal and account settings redacted (parser.RedactPayload) so
// an attempt can still be inspected or replayed, and the trail is pruned
// to its retention limits afterwards. Failures are returned but callers
// should treat them as non-fatal: the audit trail must never break
// ingestion.
func (s *Store) RecordUpload(ctx context.Context, hash string, payload []byte, outcome, detail string, shotID *int64) error {
	now := time.Now()
	if _, err := s.db.ExecContext(ctx, `
		INSERT INTO uploads (received_at, content_hash, size_bytes, outcome, detail, shot_id, payload)
		VALUES (?,?,?,?,?,?,?)`,
		now.Unix(), hash, int64(len(payload)), outcome, detail, shotID, parser.RedactPayload(payload)); err != nil {
		return err
	}
	return s.PruneUploads(ctx, now)
}

// PruneUploads enforces the audit-trail retention limits as of now.
func (s *Store) PruneUploads(ctx context.Context, now time.Time) error {
	stmts := []struct {
		query string
		args  []any
	}{
		{`UPDATE uploads SET payload = NULL
			WHERE payload IS NOT NULL AND outcome = ? AND received_at < ?`,
			[]any{UploadImported, now.Add(-ImportedPayloadRetention).Unix()}},
		{`UPDATE uploads SET payload = NULL
			WHERE payload IS NOT NULL AND outcome <> ? AND received_at < ?`,
			[]any{UploadImported, now.Add(-OtherPayloadRetention).Unix()}},
		// Newest payloads win the byte budget.
		{`UPDATE uploads SET payload = NULL WHERE id IN (
			SELECT id FROM (
				SELECT id, SUM(length(payload)) OVER (ORDER BY received_at DESC, id DESC) AS running
				FROM uploads WHERE payload IS NOT NULL
			) WHERE running > ?)`,
			[]any{MaxPayloadBytes}},
		{`DELETE FROM uploads WHERE id NOT IN (
			SELECT id FROM uploads ORDER BY received_at DESC, id DESC LIMIT ?)`,
			[]any{MaxUploadRecords}},
	}
	for _, st := range stmts {
		if _, err := s.db.ExecContext(ctx, st.query, st.args...); err != nil {
			return fmt.Errorf("pruning uploads: %w", err)
		}
	}
	return nil
}

// UploadPayload returns the stored (redacted) bytes of one recorded
// upload, or nil if the record does not exist or its payload has been
// pruned or predates payload capture.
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
