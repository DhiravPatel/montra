// Package files implements the upload/download workflow (spec §10, §20B.10):
// upload intent → backend-proxied upload with content validation → complete
// → per-request authorized, short-lived signed downloads → durable deletion.
// Clients never receive storage credentials or permanent links.
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/audit"
	"montra/backend/internal/platform/config"
	"montra/backend/internal/platform/crypto"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/identity"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/observability"
	"montra/backend/internal/platform/outbox"
	"montra/backend/internal/platform/storage"
)

// Job types.
const (
	JobDelete  = "files.delete"
	JobCleanup = "files.cleanup"
)

// Policy constrains one upload purpose.
type Policy struct {
	Area     storage.Area
	Kinds    []Kind
	MaxBytes int64
	Group    bool // requires group_id and group membership
	// NoLocation refuses images whose metadata records where they were
	// taken (Exif GPS, XMP); clients strip it before uploading.
	NoLocation bool
}

var images = []Kind{KindJPEG, KindPNG, KindWEBP, KindHEIC}

// Policies per purpose (system-generated purposes are not uploadable).
var Policies = map[string]Policy{
	"receipt":                {Area: storage.AreaPrivate, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20},
	"bill_document":          {Area: storage.AreaPrivate, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20},
	"transaction_attachment": {Area: storage.AreaPrivate, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20},
	"goal_attachment":        {Area: storage.AreaPrivate, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20},
	"subscription_invoice":   {Area: storage.AreaPrivate, Kinds: []Kind{KindPDF, KindJPEG, KindPNG}, MaxBytes: 15 << 20},
	"statement_import":       {Area: storage.AreaPrivate, Kinds: []Kind{KindCSV, KindXLSX, KindOFX, KindPDF}, MaxBytes: 10 << 20},
	"avatar":                 {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP}, MaxBytes: 5 << 20},
	"group_attachment":       {Area: storage.AreaGroup, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20, Group: true},
	"trip_document":          {Area: storage.AreaGroup, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20, Group: true},
	// Images on community posts (STOR-010): readable by whoever may see the
	// post (RLS app_files_community_read), so location metadata is refused.
	"community_media": {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP}, MaxBytes: 15 << 20, NoLocation: true},
	// Think Twice item photos: private, but a photo of something you want to
	// buy should not say where you were, so location metadata is refused too.
	"wishlist_photo": {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP}, MaxBytes: 10 << 20, NoLocation: true},
	// Lend & Borrow item photos: the other person of a shared item loan can
	// read them (RLS app_files_item_loan_read), so location metadata is refused.
	"item_loan_photo": {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP}, MaxBytes: 10 << 20, NoLocation: true},
	// Things I Own: item photos, and invoices, warranty cards and job cards
	// (images or PDF). They can go into a claim pack the person shares, so
	// images that record where they were taken are refused.
	"owned_item_photo":    {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP}, MaxBytes: 10 << 20, NoLocation: true},
	"owned_item_document": {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP, KindPDF}, MaxBytes: 15 << 20, NoLocation: true},
	// Gift Register photos: the register's co-editor can read them (RLS
	// app_files_gift_read), so location metadata is refused.
	"gift_photo": {Area: storage.AreaPrivate, Kinds: []Kind{KindJPEG, KindPNG, KindWEBP}, MaxBytes: 10 << 20, NoLocation: true},
	// Import from Splitwise: a group export (CSV) the uploader (a group admin)
	// reads once into an import draft; private to the uploader.
	"splitwise_import": {Area: storage.AreaPrivate, Kinds: []Kind{KindCSV}, MaxBytes: 10 << 20},
	// Tax Saver proofs (receipts, certificates, rent agreements): private
	// and counted in the storage allowance; they go into the proof pack the
	// person hands to an employer, so images that record where they were
	// taken are refused.
	"tax_proof": {Area: storage.AreaPrivate, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20, NoLocation: true},
	// Insurance Tracker documents (policy schedules, premium receipts, claim
	// papers): private and counted in the storage allowance; only their
	// owner can attach or read them. Images that record where they were
	// taken are refused, as for other document photos.
	"insurance_document": {Area: storage.AreaPrivate, Kinds: append(slices.Clone(images), KindPDF), MaxBytes: 15 << 20, NoLocation: true},
}

// Service implements file workflows.
type Service struct {
	DB      *database.DB
	Store   storage.Store
	Cfg     *config.Config
	Signer  *crypto.Signer
	Metrics *observability.Metrics
	TmpDir  string
	Now     func() time.Time
	// Scanner checks uploads for malware (nil = scanning off: uploads are
	// marked skipped). With it, completed uploads stay processing until the
	// files.scan job finds them clean (scan.go, JOB-001).
	Scanner filescan.Scanner
}

// FileDTO is file metadata returned to clients.
type FileDTO struct {
	ID               uuid.UUID  `json:"id"`
	Purpose          string     `json:"purpose"`
	Status           string     `json:"status" enum:"pending_upload,uploaded,processing,ready,rejected,quarantined,deleting,deleted"`
	OriginalFilename *string    `json:"original_filename,omitempty"`
	ContentType      *string    `json:"content_type,omitempty" doc:"Detected from file content"`
	SizeBytes        *int64     `json:"size_bytes,omitempty"`
	ChecksumSHA256   *string    `json:"checksum_sha256,omitempty"`
	GroupID          *uuid.UUID `json:"group_id,omitempty"`
	ImageWidth       *int32     `json:"image_width,omitempty"`
	ImageHeight      *int32     `json:"image_height,omitempty"`
	RejectionReason  *string    `json:"rejection_reason,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
}

// Row is the internal file row.
type Row struct {
	FileDTO
	OwnerID   uuid.UUID
	Area      string
	Provider  string
	Bucket    string
	ObjectKey string
	Expected  *string
	ExpSize   *int64
	TokenHash []byte
	TokenExp  *time.Time
}

const fileCols = `id, purpose, status, original_filename, detected_mime, size_bytes, checksum_sha256, group_id, image_width,
	image_height, rejection_reason, created_at, owner_user_id, storage_area, provider, bucket, object_key,
	expected_checksum_sha256, expected_size_bytes, upload_token_hash, upload_expires_at`

func scanRow(r pgx.Row) (*Row, error) {
	var f Row
	err := r.Scan(&f.ID, &f.Purpose, &f.Status, &f.OriginalFilename, &f.ContentType, &f.SizeBytes, &f.ChecksumSHA256, &f.GroupID,
		&f.ImageWidth, &f.ImageHeight, &f.RejectionReason, &f.CreatedAt, &f.OwnerID, &f.Area, &f.Provider, &f.Bucket, &f.ObjectKey,
		&f.Expected, &f.ExpSize, &f.TokenHash, &f.TokenExp)
	if err != nil {
		return nil, err
	}
	return &f, nil
}

// Get loads a file visible to the current RLS user (owner, group member for
// group files, or authorized profile viewer for avatars).
func Get(ctx context.Context, tx pgx.Tx, id uuid.UUID) (*Row, error) {
	f, err := scanRow(tx.QueryRow(ctx, `select `+fileCols+` from files where id = $1 and status <> 'deleted'`, id))
	if database.IsNoRows(err) {
		return nil, apperr.NotFound("file")
	}
	return f, database.MapError(err)
}

// UploadIntentInput requests an upload.
type UploadIntentInput struct {
	Purpose        string     `json:"purpose" enum:"receipt,bill_document,transaction_attachment,goal_attachment,subscription_invoice,statement_import,avatar,group_attachment,trip_document,community_media,wishlist_photo,item_loan_photo,gift_photo,owned_item_photo,owned_item_document,splitwise_import,tax_proof,insurance_document"`
	Filename       string     `json:"filename" minLength:"1" maxLength:"255"`
	ContentType    string     `json:"content_type" maxLength:"127" doc:"Declared type (verified server-side from content)"`
	SizeBytes      int64      `json:"size_bytes" minimum:"1"`
	ChecksumSHA256 string     `json:"checksum_sha256,omitempty" pattern:"^[0-9a-f]{64}$"`
	GroupID        *uuid.UUID `json:"group_id,omitempty"`
}

// UploadIntent tells the client how to upload.
type UploadIntent struct {
	File      FileDTO           `json:"file"`
	UploadURL string            `json:"upload_url"`
	Method    string            `json:"method" enum:"PUT"`
	Headers   map[string]string `json:"headers"`
	ExpiresAt time.Time         `json:"expires_at"`
	MaxBytes  int64             `json:"max_bytes"`
}

// CreateIntent authorizes and records an upload.
func (s *Service) CreateIntent(ctx context.Context, in UploadIntentInput) (*UploadIntent, error) {
	if s.Store.Provider() == "disabled" {
		return nil, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is not configured in this environment.")
	}
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	pol, ok := Policies[in.Purpose]
	if !ok {
		return nil, apperr.FieldError("body.purpose", "Unsupported upload purpose.")
	}
	maxBytes := min(pol.MaxBytes, s.Cfg.Storage.MaxUploadBytes)
	if in.SizeBytes > maxBytes {
		return nil, apperr.New(apperr.CodePayloadTooLarge, http.StatusRequestEntityTooLarge,
			fmt.Sprintf("Files for this purpose must be %d MB or smaller.", maxBytes>>20))
	}
	if pol.Group && in.GroupID == nil {
		return nil, apperr.FieldError("body.group_id", "A group is required for this upload.")
	}
	if !pol.Group && in.GroupID != nil {
		return nil, apperr.FieldError("body.group_id", "This upload purpose cannot belong to a group.")
	}
	name := SafeFilename(in.Filename)
	ext := strings.ToLower(strings.TrimPrefix(extOf(name), "."))
	if !allowedExt(pol, ext) {
		return nil, apperr.New(apperr.CodeUnsupportedMedia, http.StatusUnsupportedMediaType, "This file type is not accepted for this purpose.")
	}
	token := crypto.MustRandomToken(32)
	exp := s.now().Add(15 * time.Minute)
	var dto FileDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		if q := s.Cfg.Storage.UserQuotaBytes; q > 0 {
			used, err := UsedBytes(ctx, tx, uid)
			if err != nil {
				return err
			}
			if used+in.SizeBytes > q {
				return apperr.Rule("storage_quota_exceeded", fmt.Sprintf("This upload would exceed your %d MB storage allowance. Delete files you no longer need first.", q>>20),
					map[string]string{"used_bytes": strconv.FormatInt(used, 10), "quota_bytes": strconv.FormatInt(q, 10)})
			}
		}
		if pol.Group {
			var member bool
			if err := tx.QueryRow(ctx, `select montra.is_group_member($1)`, *in.GroupID).Scan(&member); err != nil {
				return err
			}
			if !member {
				return apperr.NotFound("group")
			}
		}
		var checksum *string
		if in.ChecksumSHA256 != "" {
			checksum = &in.ChecksumSHA256
		}
		var declared *string
		if ct := strings.TrimSpace(in.ContentType); ct != "" {
			declared = &ct
		}
		f, err := scanRow(tx.QueryRow(ctx, `insert into files (owner_user_id, group_id, storage_area, provider, bucket, object_key, purpose,
			original_filename, declared_mime, extension, expected_size_bytes, expected_checksum_sha256, upload_token_hash, upload_expires_at,
			retention_until)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$9,nullif($10,''),$11,$12,$13,$14, null)
			returning `+fileCols, uid, in.GroupID, string(pol.Area), s.Store.Provider(), s.Store.Bucket(pol.Area), storage.NewKey(),
			in.Purpose, name, declared, ext, in.SizeBytes, checksum, crypto.HashToken(token), exp))
		if err != nil {
			return err
		}
		dto = f.FileDTO
		return nil
	})
	if err != nil {
		return nil, database.MapError(err)
	}
	return &UploadIntent{File: dto, Method: http.MethodPut, ExpiresAt: exp, MaxBytes: maxBytes,
		UploadURL: strings.TrimRight(s.Cfg.HTTP.PublicBaseURL, "/") + "/api/v1/files/" + dto.ID.String() + "/content",
		Headers:   map[string]string{"X-Upload-Token": token, "Content-Type": "application/octet-stream"}}, nil
}

func extOf(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i:]
	}
	return ""
}

func allowedExt(p Policy, ext string) bool {
	aliases := map[string]string{"jpeg": "jpg", "heif": "heic", "qfx": "ofx", "txt": "csv"}
	if a, ok := aliases[ext]; ok {
		ext = a
	}
	for _, k := range p.Kinds {
		if k.Ext == ext {
			return true
		}
	}
	return false
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// UploadContent receives the bytes for a pending upload, validates them and
// writes them to storage.
func (s *Service) UploadContent(ctx context.Context, id uuid.UUID, token, checksumHeader string, body []byte) (*FileDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var f *Row
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		f, err = Get(ctx, tx, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	if f.OwnerID != uid {
		return nil, apperr.NotFound("file")
	}
	if f.Status != "pending_upload" || f.TokenHash == nil || f.TokenExp == nil || f.TokenExp.Before(s.now()) ||
		!crypto.ConstantTimeEqual(hex.EncodeToString(f.TokenHash), hex.EncodeToString(crypto.HashToken(token))) {
		return nil, apperr.New(apperr.CodeGone, http.StatusGone, "This upload link is invalid or has expired. Start a new upload.")
	}
	pol := Policies[f.Purpose]
	if int64(len(body)) == 0 {
		return nil, apperr.FieldError("body", "The file is empty.")
	}
	if int64(len(body)) > pol.MaxBytes {
		return nil, apperr.New(apperr.CodePayloadTooLarge, http.StatusRequestEntityTooLarge, "The file is too large.")
	}
	sum := sha256.Sum256(body)
	checksum := hex.EncodeToString(sum[:])
	reject := func(reason string) (*FileDTO, error) {
		_ = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
			_, err := tx.Exec(ctx, `update files set status = 'rejected', rejection_reason = $2, upload_token_hash = null where id = $1`, id, reason)
			return err
		})
		return nil, apperr.New(apperr.CodeUnsupportedMedia, http.StatusUnprocessableEntity, "The file was rejected: "+reason+".")
	}
	if (f.Expected != nil && *f.Expected != checksum) || (checksumHeader != "" && !strings.EqualFold(checksumHeader, checksum)) {
		return reject("checksum mismatch (the upload may be corrupted)")
	}
	if f.ExpSize != nil && *f.ExpSize != int64(len(body)) {
		return reject("size does not match the upload intent")
	}
	tmp, err := os.CreateTemp(s.TmpDir, "montra-upload-*")
	if err != nil {
		return nil, apperr.Internal(err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(body); err != nil {
		_ = tmp.Close()
		return nil, apperr.Internal(err)
	}
	if err := tmp.Close(); err != nil {
		return nil, apperr.Internal(err)
	}
	det, err := Sniff(tmp.Name(), int64(len(body)))
	if err != nil {
		return nil, apperr.Internal(err)
	}
	if det.Problem != "" {
		return reject(det.Problem)
	}
	if !slices.Contains(pol.Kinds, det.Kind) {
		return reject("the content is not an accepted type for this purpose")
	}
	if pol.NoLocation && HasLocation(tmp.Name(), det.Kind) {
		_, _ = reject(locationReason)
		return nil, errLocation()
	}
	if err := s.Store.Put(ctx, storage.Area(f.Area), f.ObjectKey, tmp.Name(), det.Kind.MIME); err != nil {
		slog.ErrorContext(ctx, "storage put failed", slog.String("provider", s.Store.Provider()), slog.Any("error", err))
		return nil, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is temporarily unavailable. Try again shortly.").WithCause(err)
	}
	if s.Metrics != nil {
		s.Metrics.StorageBytes.WithLabelValues(f.Area).Add(float64(len(body)))
	}
	var dto FileDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		var w, h *int
		if det.Width > 0 {
			w, h = &det.Width, &det.Height
		}
		row, err := scanRow(tx.QueryRow(ctx, `update files set status = 'uploaded', size_bytes = $2, checksum_sha256 = $3, detected_mime = $4,
			image_width = $5, image_height = $6, upload_token_hash = null, extension = $7, scan_status = $8
			where id = $1 and status = 'pending_upload' returning `+fileCols, id, len(body), checksum, det.Kind.MIME, w, h, det.Kind.Ext,
			s.uploadScanStatus()))
		if database.IsNoRows(err) {
			return apperr.Conflict("This upload was already completed.")
		}
		if err != nil {
			return err
		}
		dto = row.FileDTO
		return nil
	})
	return &dto, database.MapError(err)
}

// Complete finalizes an uploaded file and emits file.ready for processors.
// When the upload must be scanned it becomes processing instead, and the
// files.scan job makes it ready (or quarantined) and emits file.ready.
func (s *Service) Complete(ctx context.Context, id uuid.UUID) (*FileDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var dto FileDTO
	err = s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		f, err := Get(ctx, tx, id)
		if err != nil {
			return err
		}
		if f.OwnerID != uid {
			return apperr.NotFound("file")
		}
		switch f.Status {
		case "ready", "processing":
			dto = f.FileDTO
			return nil // idempotent
		case "quarantined":
			return filescan.Gate(ctx, tx, id)
		case "uploaded":
		default:
			return apperr.Conflict("Upload the file content before completing it.")
		}
		scanning, err := startScan(ctx, tx, f, uid)
		if err != nil {
			return err
		}
		next := "ready"
		if scanning {
			next = "processing"
		}
		row, err := scanRow(tx.QueryRow(ctx, `update files set status = $2 where id = $1 returning `+fileCols, id, next))
		if err != nil {
			return err
		}
		dto = row.FileDTO
		if err := audit.Record(ctx, tx, audit.Event{UserID: &uid, GroupID: f.GroupID, ActorUserID: &uid, EntityType: "file", EntityID: &id,
			Action: "uploaded", Changes: map[string]any{"purpose": f.Purpose, "size_bytes": f.SizeBytes}}); err != nil {
			return err
		}
		if scanning {
			return nil // the scan job emits file.ready once the file is clean
		}
		return outbox.Emit(ctx, tx, outbox.Event{Type: "file.ready", AggregateType: "file", AggregateID: id, UserID: &uid, GroupID: f.GroupID,
			Payload: map[string]any{"purpose": f.Purpose}})
	})
	return &dto, database.MapError(err)
}

// Access is a short-lived download capability.
type Access struct {
	URL         string    `json:"url"`
	ExpiresAt   time.Time `json:"expires_at"`
	ContentType string    `json:"content_type"`
	Filename    string    `json:"filename"`
	Variant     string    `json:"variant" enum:"original,thumb,preview" doc:"What the link serves: the requested variant, or original when it fell back"`
	Width       *int32    `json:"width,omitempty" doc:"Pixel size of the served variant (variants only)"`
	Height      *int32    `json:"height,omitempty"`
	Note        *string   `json:"note,omitempty" enum:"variant_pending,variant_unavailable" doc:"Set when a variant was asked for but the link serves the original: variant_pending (not rendered yet; ask again later), variant_unavailable (this file never gets one: not a decodable image or not a purpose with previews)"`
}

// Variants that can be requested from /files/{id}/access.
var accessVariants = map[string]bool{VariantThumb: true, VariantPreview: true}

// IssueAccess authorizes the caller and returns a signed URL valid for the
// configured TTL (≤ 5 minutes by default). No permanent links exist. With
// a variant (thumb, preview) the link serves the rendered variant under the
// same authorization and scan gate as the original, and falls back to the
// original (note variant_pending or variant_unavailable) when there is none.
func (s *Service) IssueAccess(ctx context.Context, id uuid.UUID, variant string) (*Access, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	if variant != "" && !accessVariants[variant] {
		return nil, apperr.FieldError("query.variant", "Choose thumb or preview.")
	}
	var f *Row
	var v *variantRow
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if f, err = Get(ctx, tx, id); err != nil {
			return err
		}
		// Not served until clean when scanning is on: file_scan_pending,
		// file_infected or file_scan_failed.
		if err := filescan.Gate(ctx, tx, id); err != nil {
			return err
		}
		if variant != "" && f.Status == "ready" {
			v, err = getVariant(ctx, tx, id, variant)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	if f.Status != "ready" && f.Status != "uploaded" && f.Status != "processing" {
		return nil, apperr.Conflict("This file is not available.")
	}
	ttl := s.Cfg.Storage.SignedURLTTL
	name := "file"
	if f.OriginalFilename != nil {
		name = *f.OriginalFilename
	}
	out := &Access{ExpiresAt: s.now().Add(ttl), Filename: name, Variant: "original", ContentType: "application/octet-stream"}
	if f.ContentType != nil {
		out.ContentType = *f.ContentType
	}
	path := "/api/v1/files/" + id.String() + "/content"
	switch {
	case v != nil:
		path = variantPath(id, variant)
		out.Variant, out.ContentType, out.Width, out.Height = variant, v.ContentType, &v.Width, &v.Height
		out.Filename = variantFilename(name, variant, v.ContentType)
	case variant != "":
		note := "variant_pending"
		if !variantEligible(f) {
			note = "variant_unavailable"
		}
		out.Note = &note
	}
	out.URL = s.Signer.SignURL(s.Cfg.HTTP.PublicBaseURL, path, uid.String(), ttl, s.now())
	return out, nil
}

func variantPath(id uuid.UUID, variant string) string {
	return "/api/v1/files/" + id.String() + "/variants/" + variant
}

// variantFilename names a variant download after the original ("bill.jpg"
// → "bill-thumb.jpg").
func variantFilename(name, variant, ct string) string {
	base := strings.TrimSuffix(name, extOf(name))
	ext := ".jpg"
	if ct == KindPNG.MIME {
		ext = ".png"
	}
	return base + "-" + variant + ext
}

// OpenSigned validates a signed URL and re-checks authorization for the
// subject (so revoked group membership immediately blocks downloads).
func (s *Service) OpenSigned(ctx context.Context, id uuid.UUID, sub, exp, sig string) (*Row, io.ReadCloser, error) {
	f, rc, _, err := s.openSigned(ctx, id, "", sub, exp, sig)
	return f, rc, err
}

// Served describes what a signed download streams.
type Served struct {
	ContentType string
	Filename    string
	Size        int64
}

// OpenSignedVariant is OpenSigned for a rendered variant: the same
// authorization and scan gate as the original; 404 while the variant does
// not exist.
func (s *Service) OpenSignedVariant(ctx context.Context, id uuid.UUID, variant, sub, exp, sig string) (Served, io.ReadCloser, error) {
	if !accessVariants[variant] {
		return Served{}, nil, apperr.NotFound("file")
	}
	_, rc, served, err := s.openSigned(ctx, id, variant, sub, exp, sig)
	return served, rc, err
}

func (s *Service) openSigned(ctx context.Context, id uuid.UUID, variant, sub, exp, sig string) (*Row, io.ReadCloser, Served, error) {
	path := "/api/v1/files/" + id.String() + "/content"
	if variant != "" {
		path = variantPath(id, variant)
	}
	if !s.Signer.VerifyURL(path, sub, exp, sig, s.now()) {
		return nil, nil, Served{}, apperr.New(apperr.CodeGone, http.StatusGone, "This download link is invalid or has expired.")
	}
	uid, err := uuid.Parse(sub)
	if err != nil {
		return nil, nil, Served{}, apperr.NotFound("file")
	}
	var f *Row
	var v *variantRow
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		var err error
		if f, err = Get(ctx, tx, id); err != nil {
			return err
		}
		if err := filescan.Gate(ctx, tx, id); err != nil { // never stream a file that is not clean
			return err
		}
		if variant != "" {
			if v, err = getVariant(ctx, tx, id, variant); err == nil && v == nil {
				return apperr.NotFound("file")
			}
		}
		return err
	})
	if err != nil {
		return nil, nil, Served{}, err
	}
	key := f.ObjectKey
	served := Served{ContentType: "application/octet-stream", Filename: "file"}
	if f.ContentType != nil {
		served.ContentType = *f.ContentType
	}
	if f.OriginalFilename != nil {
		served.Filename = *f.OriginalFilename
	}
	if f.SizeBytes != nil {
		served.Size = *f.SizeBytes
	}
	if v != nil {
		key = v.ObjectKey
		served = Served{ContentType: v.ContentType, Filename: variantFilename(served.Filename, variant, v.ContentType), Size: v.Bytes}
	}
	rc, err := s.Store.Open(ctx, storage.Area(f.Area), key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil, Served{}, apperr.NotFound("file")
	}
	if err != nil {
		return nil, nil, Served{}, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is temporarily unavailable.").WithCause(err)
	}
	return f, rc, served, nil
}

// ReadOwned loads a ready file's content for server-side processing
// (imports, receipt extraction). The caller's transaction scope must see the
// file; ownership and purpose are checked explicitly and the size is capped.
func (s *Service) ReadOwned(ctx context.Context, tx pgx.Tx, id, owner uuid.UUID, purpose string, maxBytes int64) ([]byte, *Row, error) {
	f, err := Get(ctx, tx, id)
	if err != nil {
		return nil, nil, err
	}
	if f.OwnerID != owner || f.Purpose != purpose {
		return nil, nil, apperr.NotFound("file")
	}
	if f.Status != "ready" {
		return nil, nil, apperr.Conflict("The file is not ready yet.")
	}
	rc, err := s.Store.Open(ctx, storage.Area(f.Area), f.ObjectKey)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, nil, apperr.NotFound("file")
	}
	if err != nil {
		return nil, nil, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is temporarily unavailable.").WithCause(err)
	}
	defer func() { _ = rc.Close() }()
	data, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, nil, apperr.Unavailable(apperr.CodeStorageUnavailable, "File storage is temporarily unavailable.").WithCause(err)
	}
	if int64(len(data)) > maxBytes {
		return nil, nil, apperr.New(apperr.CodePayloadTooLarge, http.StatusRequestEntityTooLarge, "The file is too large to process.")
	}
	return data, f, nil
}

// Delete marks a file for durable deletion (uploader only).
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return err
	}
	return database.MapError(s.DB.WithUserTx(ctx, uid, func(tx pgx.Tx) error {
		f, err := Get(ctx, tx, id)
		if err != nil {
			return err
		}
		if f.OwnerID != uid {
			// Only the uploader deletes a file; group admins unlink attachments instead.
			return apperr.Forbidden()
		}
		return MarkDeleting(ctx, tx, f, uid)
	}))
}

// MarkDeleting schedules the durable deletion of a file inside the
// caller's transaction, which has already authorized actor: the row becomes
// deleting, attachment links are removed, the deletion is audited and the
// files.delete job removes the stored object, then marks the row deleted.
// Delete and the owners of generated files (report exports) share it.
func MarkDeleting(ctx context.Context, tx pgx.Tx, f *Row, actor uuid.UUID) error {
	if _, err := tx.Exec(ctx, `update files set status = 'deleting', deleted_at = now() where id = $1`, f.ID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `delete from transaction_attachments where file_id = $1`, f.ID); err != nil {
		return err
	}
	if err := audit.Record(ctx, tx, audit.Event{UserID: &f.OwnerID, GroupID: f.GroupID, ActorUserID: &actor, EntityType: "file", EntityID: &f.ID, Action: "deleted"}); err != nil {
		return err
	}
	_, _, err := jobs.Enqueue(ctx, tx, jobs.Spec{Type: JobDelete, UserID: &actor, Payload: map[string]string{"file_id": f.ID.String()},
		DedupeKey: "files.delete:" + f.ID.String()})
	return err
}

// RegisterJobs registers worker handlers (worker role, system scope).
func (s *Service) RegisterJobs(reg *jobs.Registry) {
	reg.Register(JobDelete, func(ctx context.Context, j jobs.Job) error {
		var p struct {
			FileID uuid.UUID `json:"file_id"`
		}
		if err := j.Decode(&p); err != nil {
			return err
		}
		return s.purge(ctx, p.FileID)
	}, jobs.WithTimeout(2*time.Minute))
	reg.Register(JobScan, s.scan, jobs.WithTimeout(5*time.Minute), jobs.WithConcurrency(2))
	reg.Register(JobPreview, s.preview, jobs.WithTimeout(previewTimeout), jobs.WithConcurrency(2))
	reg.Register(JobCleanup, func(ctx context.Context, _ jobs.Job) error { return s.cleanup(ctx) },
		jobs.WithTimeout(10*time.Minute), jobs.WithConcurrency(1))
}

// purge removes the stored object then marks the row deleted (idempotent).
func (s *Service) purge(ctx context.Context, id uuid.UUID) error {
	var area, key, status string
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `select storage_area, object_key, status from files where id = $1`, id).Scan(&area, &key, &status)
	})
	if database.IsNoRows(err) || status == "deleted" {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.purgeVariants(ctx, id, area); err != nil {
		return err
	}
	if err := s.Store.Delete(ctx, storage.Area(area), key); err != nil && !errors.Is(err, storage.ErrDisabled) {
		return jobs.WithCode("storage_delete_failed", err)
	}
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `update files set status = 'deleted', deleted_at = coalesce(deleted_at, now()), upload_token_hash = null where id = $1`, id)
		return err
	})
}

// PurgeUserFiles deletes every stored object of a user (account deletion).
func (s *Service) PurgeUserFiles(ctx context.Context, userID uuid.UUID) (int, error) {
	var ids []uuid.UUID
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select id from files where owner_user_id = $1 and status <> 'deleted'`, userID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			ids = append(ids, id)
		}
		return rows.Err()
	})
	if err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.purge(ctx, id); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// cleanup expires abandoned uploads and purges objects past retention.
func (s *Service) cleanup(ctx context.Context) error {
	var stale []uuid.UUID
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `update files set status = 'rejected', rejection_reason = 'upload not completed', upload_token_hash = null
			where status = 'pending_upload' and created_at < now() - make_interval(secs => $1)`, s.Cfg.Product.Retention.TempFiles.Seconds()); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select id from files where (status in ('rejected','deleting') and updated_at < now() - interval '1 hour')
			or (retention_until is not null and retention_until < now() and status <> 'deleted') limit 500`)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id uuid.UUID
			if err := rows.Scan(&id); err != nil {
				return err
			}
			stale = append(stale, id)
		}
		return rows.Err()
	})
	if err != nil {
		return err
	}
	for _, id := range stale {
		if err := s.purge(ctx, id); err != nil {
			return err
		}
	}
	return nil
}

// Metadata returns file metadata visible to the caller.
func (s *Service) Metadata(ctx context.Context, id uuid.UUID) (*FileDTO, error) {
	uid, err := identity.UserID(ctx)
	if err != nil {
		return nil, err
	}
	var out FileDTO
	err = s.DB.WithUserReadTx(ctx, uid, func(tx pgx.Tx) error {
		f, err := Get(ctx, tx, id)
		if err != nil {
			return err
		}
		out = f.FileDTO
		return nil
	})
	return &out, err
}

// UsedBytes is a user's stored file volume, counting uploads in flight at
// their declared size (so parallel uploads cannot bypass the allowance) and
// the rendered variants of their images.
func UsedBytes(ctx context.Context, tx pgx.Tx, uid uuid.UUID) (int64, error) {
	var used int64
	err := tx.QueryRow(ctx, `select coalesce(sum(coalesce(f.size_bytes, f.expected_size_bytes, 0)), 0)::bigint
		+ coalesce((select sum(v.bytes) from file_variants v join files f on f.id = v.file_id
			where f.owner_user_id = $1 and f.status not in ('rejected','deleting','deleted')), 0)::bigint
		from files f where f.owner_user_id = $1 and f.status not in ('rejected','deleting','deleted')`, uid).Scan(&used)
	return used, err
}
