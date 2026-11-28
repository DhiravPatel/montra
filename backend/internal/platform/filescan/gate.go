package filescan

import (
	"context"
	"time"

	"github.com/google/uuid"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/database"
)

// File states that matter for scanning (files.status / files.scan_status).
//
// With scanning on, an upload moves uploaded (scan_status not_scanned) →
// processing on complete → ready + clean, or quarantined + infected. A scan
// that keeps failing after its retries leaves processing + error. With
// scanning off, uploads are marked skipped and become ready on complete.
const (
	ScanNotScanned = "not_scanned"
	ScanClean      = "clean"
	ScanInfected   = "infected"
	ScanError      = "error"
	ScanSkipped    = "skipped"
)

// RetryAfter is the hint sent with file_scan_pending.
const RetryAfter = 5 * time.Second

// Check decides whether a file in this state may be served or used.
// It returns nil when scanning does not block it (consumers still apply
// their own status rules, such as requiring ready), or one of:
//
//   - 409 CONFLICT file_scan_pending: the file is still being checked; retry
//     later (Retry-After);
//   - 409 CONFLICT file_infected: malware was found; the file is quarantined
//     and never served;
//   - 409 CONFLICT file_scan_failed: the file could not be checked; upload it
//     again.
func Check(id uuid.UUID, status, scanStatus string) error {
	params := map[string]string{"file_id": id.String()}
	switch {
	case status == "quarantined" || scanStatus == ScanInfected:
		return apperr.ConflictCode("file_infected", "This file was blocked because it contains malware. Delete it and upload a clean copy.", params)
	case scanStatus == ScanError && (status == "processing" || status == "uploaded"):
		return apperr.ConflictCode("file_scan_failed", "We couldn't check this file for malware. Delete it and upload it again.", params)
	case scanStatus == ScanNotScanned && (status == "processing" || status == "uploaded"):
		return apperr.ConflictCode("file_scan_pending", "We're still checking this file. Try again in a moment.", params).WithRetryAfter(RetryAfter)
	}
	return nil
}

// Gate applies Check to a stored file inside the caller's transaction (so
// RLS decides visibility). A file the caller cannot see is not an error
// here: the caller's own lookup reports it.
func Gate(ctx context.Context, q database.Querier, id uuid.UUID) error {
	var status, scan string
	err := q.QueryRow(ctx, `select status, scan_status from files where id = $1`, id).Scan(&status, &scan)
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return database.MapError(err)
	}
	return Check(id, status, scan)
}

// FromConfig returns the configured scanner, or nil when scanning is off
// (FILE_SCAN_CLAMD_ADDR empty).
func FromConfig(c config.FileScanConfig) Scanner {
	if c.ClamdAddr == "" {
		return nil
	}
	return NewClamd(c.ClamdAddr, c.Timeout)
}

// Status labels the scanning mode for the readiness report.
func Status(c config.FileScanConfig) string {
	if c.ClamdAddr == "" {
		return "disabled"
	}
	return "clamd"
}
