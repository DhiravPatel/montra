package files

import (
	"context"
	"errors"
	"io"
	"log/slog"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
	"montra/backend/internal/platform/storage"
)

// JobScan checks a completed upload for malware (JOB-001).
const JobScan = "files.scan"

// scanMaxAttempts spreads retries over about an hour of clamd outage
// (exponential backoff capped at one hour, plus the breaker cool-down).
const scanMaxAttempts = 12

// uploadScanStatus is the scan_status an upload starts with: not_scanned
// when scanning is on (it must be scanned before use), skipped otherwise.
func (s *Service) uploadScanStatus() string {
	if s.Scanner != nil {
		return filescan.ScanNotScanned
	}
	return filescan.ScanSkipped
}

// startScan moves a completed upload that still needs a scan to
// processing and queues the scan job in the caller's transaction. It
// reports false when the file does not need one (scanning was off at
// upload).
func startScan(ctx context.Context, tx pgx.Tx, f *Row, actor uuid.UUID) (bool, error) {
	var scan string
	if err := tx.QueryRow(ctx, `select scan_status from files where id = $1`, f.ID).Scan(&scan); err != nil {
		return false, err
	}
	if scan != filescan.ScanNotScanned {
		return false, nil
	}
	_, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobScan, UserID: &actor, Payload: map[string]string{"file_id": f.ID.String()},
		DedupeKey: JobScan + ":" + f.ID.String(), MaxAttempts: scanMaxAttempts, Priority: 40})
	return true, err
}

type scanTarget struct {
	status, scan, area, key, purpose string
	owner                            uuid.UUID
	group                            *uuid.UUID
}

// scan runs one scan attempt (worker, system scope). It is idempotent: a
// file that is no longer waiting for a scan is left alone.
func (s *Service) scan(ctx context.Context, j jobs.Job) error {
	var p struct {
		FileID uuid.UUID `json:"file_id"`
	}
	if err := j.Decode(&p); err != nil {
		return err
	}
	var t scanTarget
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select status, scan_status, storage_area, object_key, purpose, owner_user_id, group_id from files where id = $1`,
			p.FileID).Scan(&t.status, &t.scan, &t.area, &t.key, &t.purpose, &t.owner, &t.group)
	})
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if t.status != "processing" || (t.scan != filescan.ScanNotScanned && t.scan != filescan.ScanError) {
		return nil
	}
	if s.Scanner == nil {
		// Scanning was turned off after this upload was queued.
		s.countScan(filescan.ScanSkipped)
		return s.recordVerdict(ctx, p.FileID, t, filescan.Verdict{}, filescan.ScanSkipped)
	}
	rc, err := s.Store.Open(ctx, storage.Area(t.area), t.key)
	if errors.Is(err, storage.ErrNotFound) {
		s.countScan("rejected")
		return jobs.Permanent(jobs.WithCode("file_missing", s.recordScanError(ctx, p.FileID, t, err)))
	}
	if err != nil {
		return jobs.WithCode("storage_unavailable", err)
	}
	defer func() { _ = rc.Close() }()
	v, err := s.Scanner.Scan(ctx, io.LimitReader(rc, s.Cfg.Storage.MaxUploadBytes+1))
	switch {
	case errors.Is(err, filescan.ErrRejected):
		s.countScan("rejected")
		return jobs.Permanent(jobs.WithCode("file_scan_rejected", s.recordScanError(ctx, p.FileID, t, err)))
	case err != nil:
		s.countScan("unavailable")
		if j.Attempt >= j.MaxAttempts {
			// Last attempt: consumers now get file_scan_failed instead of
			// waiting forever. An operator retry (admin jobs) scans again.
			err = s.recordScanError(ctx, p.FileID, t, err)
		}
		return jobs.WithCode(filescan.ErrorCode, err)
	case v.Infected:
		s.countScan(filescan.ScanInfected)
		return s.recordVerdict(ctx, p.FileID, t, v, filescan.ScanInfected)
	default:
		s.countScan(filescan.ScanClean)
		return s.recordVerdict(ctx, p.FileID, t, v, filescan.ScanClean)
	}
}

func (s *Service) countScan(result string) {
	if s.Metrics != nil {
		s.Metrics.FileScans.WithLabelValues(result).Inc()
	}
}

func (s *Service) scannerName() string {
	if s.Scanner == nil {
		return "none"
	}
	return s.Scanner.Name()
}

// recordVerdict applies a scan result: clean (or skipped) files become
// ready and emit file.ready; infected files are quarantined, never served,
// and recorded as a security event. Every result is audited.
func (s *Service) recordVerdict(ctx context.Context, id uuid.UUID, t scanTarget, v filescan.Verdict, result string) error {
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		status, reason := "ready", (*string)(nil)
		if result == filescan.ScanInfected {
			r := "malware detected"
			status, reason = "quarantined", &r
		}
		tag, err := tx.Exec(ctx, `update files set status = $2, scan_status = $3, rejection_reason = coalesce($4, rejection_reason)
			where id = $1 and status = 'processing'`, id, status, result, reason)
		if err != nil || tag.RowsAffected() == 0 {
			return err
		}
		changes := map[string]any{"result": result, "scanner": s.scannerName(), "purpose": t.purpose}
		action := "scanned"
		if result == filescan.ScanInfected {
			action = "quarantined"
			changes["signature"] = v.Signature
		}
		if err := audit.Record(ctx, tx, audit.Event{UserID: &t.owner, GroupID: t.group, ActorKind: "system", EntityType: "file",
			EntityID: &id, Action: action, Changes: changes}); err != nil {
			return err
		}
		if result == filescan.ScanInfected {
			slog.WarnContext(ctx, "upload quarantined: malware detected", slog.String("file_id", id.String()), slog.String("signature", v.Signature))
			return audit.Security(ctx, tx, "", audit.SecurityEvent{UserID: &t.owner, Type: "file_malware_detected", Severity: "warning",
				Details: map[string]any{"file_id": id.String(), "purpose": t.purpose, "signature": v.Signature, "scanner": s.scannerName()}})
		}
		return outbox.Emit(ctx, tx, outbox.Event{Type: "file.ready", AggregateType: "file", AggregateID: id, UserID: &t.owner, GroupID: t.group,
			Payload: map[string]any{"purpose": t.purpose}})
	})
}

// recordScanError marks a file that could not be scanned (scan_status
// error; it stays processing and is never served) and returns cause, or
// the database error if recording failed.
func (s *Service) recordScanError(ctx context.Context, id uuid.UUID, t scanTarget, cause error) error {
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `update files set scan_status = 'error' where id = $1 and status = 'processing'`, id)
		if err != nil || tag.RowsAffected() == 0 || t.scan == filescan.ScanError {
			return err
		}
		return audit.Record(ctx, tx, audit.Event{UserID: &t.owner, GroupID: t.group, ActorKind: "system", EntityType: "file",
			EntityID: &id, Action: "scan_failed", Changes: map[string]any{"result": filescan.ScanError, "scanner": s.scannerName()}})
	})
	if err != nil {
		return err
	}
	return cause
}
