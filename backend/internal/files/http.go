package files

import (
	"context"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"

	"montra/backend/internal/platform/httpx"
	"montra/backend/internal/platform/ratelimit"
)

// scanCodes documents the malware-scanning refusals (filescan.Check).
const scanCodes = "Files are served only when clean while malware scanning is on. 409 CONFLICT codes: " +
	"file_scan_pending (file_id; still being checked, Retry-After), file_infected (file_id; quarantined, never served), " +
	"file_scan_failed (file_id; could not be checked, upload it again)."

func describe(op huma.Operation, description string) huma.Operation {
	op.Description = description
	return op
}

// Routes mounts the file endpoints.
func (s *Service) Routes(api huma.API) {
	const tag = "Files"
	upload := func(op huma.Operation) huma.Operation { return httpx.Rate(op, ratelimit.Upload.Name) }

	httpx.Protected(api, httpx.Created(upload(httpx.Op("files-upload-intent", http.MethodPost, "/files/upload-intent",
		"Authorize an upload and receive a single-use upload URL", tag))),
		func(ctx context.Context, in *struct{ Body UploadIntentInput }) (*httpx.Response[UploadIntent], error) {
			out, err := s.CreateIntent(ctx, in.Body)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	maxBody := int64(20 << 20)
	if s.Cfg != nil && s.Cfg.Storage.MaxUploadBytes > 0 {
		maxBody = s.Cfg.Storage.MaxUploadBytes
	}
	httpx.Protected(api, httpx.MaxBody(upload(httpx.Op("files-upload-content", http.MethodPut, "/files/{fileId}/content",
		"Upload file bytes (validated by content, size and checksum)", tag)), maxBody),
		func(ctx context.Context, in *struct {
			FileID   uuid.UUID `path:"fileId"`
			Token    string    `header:"X-Upload-Token" required:"true" maxLength:"128"`
			Checksum string    `header:"X-Upload-Checksum" maxLength:"64" doc:"Optional SHA-256 hex of the content"`
			RawBody  []byte    `contentType:"application/octet-stream"`
		}) (*httpx.Response[FileDTO], error) {
			out, err := s.UploadContent(ctx, in.FileID, in.Token, in.Checksum, in.RawBody)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Protected(api, describe(httpx.Op("files-complete", http.MethodPost, "/files/{fileId}/complete", "Finalize an uploaded file", tag),
		"Returns status ready, or processing while malware scanning is on: poll GET /files/{fileId} until it is ready "+
			"(or quarantined). 409 CONFLICT codes: file_infected (file_id)."),
		func(ctx context.Context, in *struct {
			FileID uuid.UUID `path:"fileId"`
		}) (*httpx.Response[FileDTO], error) {
			out, err := s.Complete(ctx, in.FileID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Protected(api, httpx.Op("files-get", http.MethodGet, "/files/{fileId}", "Get file metadata", tag),
		func(ctx context.Context, in *struct {
			FileID uuid.UUID `path:"fileId"`
		}) (*httpx.Response[FileDTO], error) {
			out, err := s.Metadata(ctx, in.FileID)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Protected(api, httpx.Errs(describe(httpx.Op("files-access", http.MethodGet, "/files/{fileId}/access",
		"Issue a short-lived download URL (authorization checked on every call)", tag), scanCodes+
		" With variant=thumb (≤ 256 px) or preview (≤ 1024 px) the link serves the rendered image variant (files.preview job; "+
		"JPEG, or PNG when the source has transparency; metadata stripped) under the same authorization and scan gate. While the "+
		"variant is not rendered, or the file never gets one, the link serves the original and note says why (variant_pending, "+
		"variant_unavailable); this is not an error."), http.StatusConflict),
		func(ctx context.Context, in *struct {
			FileID  uuid.UUID `path:"fileId"`
			Variant string    `query:"variant" enum:"thumb,preview," doc:"Rendered variant to link to (default: the original)"`
		}) (*httpx.Response[Access], error) {
			out, err := s.IssueAccess(ctx, in.FileID, in.Variant)
			if err != nil {
				return nil, err
			}
			return httpx.OK(ctx, *out), nil
		})

	httpx.Public(api, httpx.Errs(describe(httpx.Op("files-download", http.MethodGet, "/files/{fileId}/content",
		"Download via a signed URL from /files/{fileId}/access", tag), scanCodes), http.StatusConflict, http.StatusGone),
		func(ctx context.Context, in *struct {
			FileID uuid.UUID `path:"fileId"`
			Exp    string    `query:"exp" maxLength:"20"`
			Sub    string    `query:"sub" maxLength:"64"`
			Sig    string    `query:"sig" maxLength:"128"`
		}) (*huma.StreamResponse, error) {
			f, rc, err := s.OpenSigned(ctx, in.FileID, in.Sub, in.Exp, in.Sig)
			if err != nil {
				return nil, err
			}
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
			return stream(ctx, served, rc), nil
		})

	httpx.Public(api, httpx.Errs(describe(httpx.Op("files-download-variant", http.MethodGet, "/files/{fileId}/variants/{variant}",
		"Download a rendered image variant via a signed URL from /files/{fileId}/access?variant=", tag), scanCodes), http.StatusConflict, http.StatusGone),
		func(ctx context.Context, in *struct {
			FileID  uuid.UUID `path:"fileId"`
			Variant string    `path:"variant" enum:"thumb,preview"`
			Exp     string    `query:"exp" maxLength:"20"`
			Sub     string    `query:"sub" maxLength:"64"`
			Sig     string    `query:"sig" maxLength:"128"`
		}) (*huma.StreamResponse, error) {
			served, rc, err := s.OpenSignedVariant(ctx, in.FileID, in.Variant, in.Sub, in.Exp, in.Sig)
			if err != nil {
				return nil, err
			}
			return stream(ctx, served, rc), nil
		})

	httpx.Protected(api, httpx.Op("files-delete", http.MethodDelete, "/files/{fileId}", "Delete a file (removed from storage by a durable job)", tag),
		func(ctx context.Context, in *struct {
			FileID uuid.UUID `path:"fileId"`
		}) (*httpx.Response[httpx.Empty], error) {
			if err := s.Delete(ctx, in.FileID); err != nil {
				return nil, err
			}
			return httpx.Done(ctx), nil
		})
}

// stream serves a file's bytes with the download headers: images inline,
// everything else as an attachment, never sniffed, sandboxed.
func stream(ctx context.Context, served Served, rc io.ReadCloser) *huma.StreamResponse {
	disp := "attachment"
	if strings.HasPrefix(served.ContentType, "image/") {
		disp = "inline"
	}
	return &huma.StreamResponse{Body: func(hctx huma.Context) {
		defer func() { _ = rc.Close() }()
		hctx.SetHeader("Content-Type", served.ContentType)
		hctx.SetHeader("Content-Disposition", mime.FormatMediaType(disp, map[string]string{"filename": served.Filename}))
		hctx.SetHeader("X-Content-Type-Options", "nosniff")
		hctx.SetHeader("Content-Security-Policy", "sandbox; default-src 'none'")
		if served.Size > 0 {
			hctx.SetHeader("Content-Length", strconv.FormatInt(served.Size, 10))
		}
		hctx.SetStatus(http.StatusOK)
		if _, err := io.Copy(hctx.BodyWriter(), rc); err != nil {
			slog.WarnContext(ctx, "download interrupted", slog.Any("error", err))
		}
	}}
}
