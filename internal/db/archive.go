package db

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/kalverra/parlay-club/internal/ingest/archive"
)

var gzipWriterPool = sync.Pool{
	New: func() any {
		writer, err := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		if err != nil {
			panic(err)
		}
		return writer
	},
}

// SaveAPIResponse stores one archived response. The body is hashed and
// gzipped, then inserted only when that hash is new; the response row always
// goes in. Both inserts share one transaction, so a body is never recorded
// without the response that points at it. A summary key keeps only its newest
// row, because eval reads just the current summary and every extra row only
// grew the archive. It satisfies archive.Sink.
func (s *Store) SaveAPIResponse(ctx context.Context, record archive.Record) error {
	sum := sha256.Sum256(record.Body)
	sha := hex.EncodeToString(sum[:])

	err := s.TxNamed(ctx, "save_api_response", func(tx *Store) error {
		var exists int
		err := tx.conn().QueryRowContext(ctx, `SELECT 1 FROM api_bodies WHERE sha256 = ?`, sha).Scan(&exists)
		if errors.Is(err, sql.ErrNoRows) {
			compressed, compErr := gzipBody(record.Body)
			if compErr != nil {
				return compErr
			}
			if _, err := tx.conn().ExecContext(ctx, `
				INSERT OR IGNORE INTO api_bodies (sha256, encoding, size, body)
				VALUES (?, 'gzip', ?, ?)`,
				sha,
				len(record.Body),
				compressed,
			); err != nil {
				return fmt.Errorf("insert body: %w", err)
			}
		} else if err != nil {
			return fmt.Errorf("check body: %w", err)
		}

		if _, err := tx.conn().ExecContext(ctx, `
			INSERT INTO api_responses (
				source, key, method, url, status, fetched_at, duration_ms,
				body_sha256, credits_remaining, credits_used
			)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			record.Source,
			record.Key,
			record.Method,
			record.URL,
			record.Status,
			formatTimestamp(record.FetchedAt),
			record.Duration.Milliseconds(),
			sha,
			nullableInt(record.CreditsRemaining),
			nullableInt(record.CreditsUsed),
		); err != nil {
			return fmt.Errorf("insert response: %w", err)
		}

		if strings.HasPrefix(record.Key, archiveSummaryKeyPrefix) {
			if err := replaceOlderSummaryResponses(ctx, tx, record.Key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("save API response %s: %w", record.Key, err)
	}
	return nil
}

// replaceOlderSummaryResponses keeps only the newest archived row for a summary
// key. Every insert takes a larger INTEGER PRIMARY KEY, so EvalWatermark's
// MAX(id) still moves on each write even though one row survives. Bodies the
// deleted rows alone referenced are removed with them.
func replaceOlderSummaryResponses(ctx context.Context, tx *Store, key string) error {
	const superseded = `
		SELECT DISTINCT body_sha256 FROM api_responses
		WHERE key = ? AND id < (SELECT MAX(id) FROM api_responses WHERE key = ?)`

	rows, err := tx.conn().QueryContext(ctx, superseded, key, key)
	if err != nil {
		return fmt.Errorf("list superseded summary bodies: %w", err)
	}
	var hashes []string
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan superseded summary body: %w", err)
		}
		hashes = append(hashes, sha)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("list superseded summary bodies: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("list superseded summary bodies: %w", err)
	}

	if _, err := tx.conn().ExecContext(ctx, `
		DELETE FROM api_responses
		WHERE key = ? AND id < (SELECT MAX(id) FROM api_responses WHERE key = ?)`,
		key, key,
	); err != nil {
		return fmt.Errorf("delete superseded summary responses: %w", err)
	}

	for _, sha := range hashes {
		if _, err := tx.conn().ExecContext(ctx, `
			DELETE FROM api_bodies
			WHERE sha256 = ?
			  AND NOT EXISTS (SELECT 1 FROM api_responses WHERE body_sha256 = ?)`,
			sha, sha,
		); err != nil {
			return fmt.Errorf("delete superseded summary body: %w", err)
		}
	}
	return nil
}

// gzipBody compresses body for storage. JSON compresses roughly tenfold, and
// the archive keeps the uncompressed size alongside the compressed bytes.
func gzipBody(body []byte) ([]byte, error) {
	var buf bytes.Buffer
	writer := gzipWriterPool.Get().(*gzip.Writer)
	writer.Reset(&buf)
	defer func() {
		writer.Reset(io.Discard)
		gzipWriterPool.Put(writer)
	}()
	if _, err := writer.Write(body); err != nil {
		return nil, fmt.Errorf("gzip body: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("gzip body: %w", err)
	}
	return buf.Bytes(), nil
}

// decodeBody reverses the storage encoding named in api_bodies.encoding. Only
// gzip exists today, but the column lets a later change add another one.
func decodeBody(encoding string, compressed []byte) ([]byte, error) {
	if encoding != "gzip" {
		return nil, fmt.Errorf("unknown body encoding %q", encoding)
	}

	reader, err := gzip.NewReader(bytes.NewReader(compressed))
	if err != nil {
		return nil, fmt.Errorf("open gzip body: %w", err)
	}
	defer func() { _ = reader.Close() }()

	body, err := io.ReadAll(reader)
	if err != nil {
		return nil, fmt.Errorf("read gzip body: %w", err)
	}
	return body, nil
}
