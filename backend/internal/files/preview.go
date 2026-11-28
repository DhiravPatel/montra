package files

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/image/draw"

	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
	"montra/backend/internal/platform/jobs"
	"montra/backend/internal/platform/outbox"
	"montra/backend/internal/platform/storage"
)

// JobPreview renders the thumb and preview variants of a ready image
// (JOB-001 "preview generation"). It is queued by the file.ready outbox
// event; non-image files and purposes without previews are skipped.
const JobPreview = "files.preview"

// Variant names.
const (
	VariantThumb   = "thumb"
	VariantPreview = "preview"
)

// Variant sizes: the longest edge after scaling (never upscaled).
const (
	ThumbMaxEdge   = 256
	PreviewMaxEdge = 1024
	jpegQuality    = 80
)

// previewPurposes are the upload purposes whose images get variants:
// what the clients show as small images (lists, grids, avatars).
var previewPurposes = map[string]bool{"receipt": true, "transaction_attachment": true, "group_attachment": true,
	"trip_document": true, "community_media": true, "avatar": true, "wishlist_photo": true, "item_loan_photo": true, "gift_photo": true,
	"owned_item_photo": true, "owned_item_document": true, "tax_proof": true, "insurance_document": true}

// previewKinds are the decodable image kinds (HEIC is not decodable in Go).
var previewKinds = map[string]Kind{KindJPEG.MIME: KindJPEG, KindPNG.MIME: KindPNG, KindWEBP.MIME: KindWEBP}

// VariantInfo is a rendered variant.
type VariantInfo struct {
	Variant     string
	ContentType string
	Width       int
	Height      int
	Data        []byte
}

// ErrImageTooLarge is returned by RenderVariants when the image exceeds
// the decoder limits (decompression bomb guard).
var ErrImageTooLarge = errors.New("image exceeds the size limits")

// RenderVariants decodes a JPEG, PNG or WebP image, applies its Exif
// orientation, drops every piece of metadata (the output is re-encoded
// from pixels) and returns the thumb and preview variants: JPEG quality 80,
// or PNG when the source has transparency. Images larger than the sniff
// limits are refused before decoding.
func RenderVariants(src []byte) ([]VariantInfo, error) {
	cfg, format, err := image.DecodeConfig(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("decode image header: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxImageSide || cfg.Height > maxImageSide || cfg.Width*cfg.Height > maxImagePixels {
		return nil, ErrImageTooLarge
	}
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil {
		return nil, fmt.Errorf("decode %s image: %w", format, err)
	}
	img = orient(img, Orientation(src))
	alpha := hasAlpha(img)
	out := make([]VariantInfo, 0, 2)
	for _, v := range []struct {
		name string
		max  int
	}{{VariantPreview, PreviewMaxEdge}, {VariantThumb, ThumbMaxEdge}} {
		scaled := scaleDown(img, v.max)
		var buf bytes.Buffer
		ct := KindJPEG.MIME
		if alpha {
			ct = KindPNG.MIME
			err = (&png.Encoder{CompressionLevel: png.DefaultCompression}).Encode(&buf, scaled)
		} else {
			err = jpeg.Encode(&buf, scaled, &jpeg.Options{Quality: jpegQuality})
		}
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", v.name, err)
		}
		b := scaled.Bounds()
		out = append(out, VariantInfo{Variant: v.name, ContentType: ct, Width: b.Dx(), Height: b.Dy(), Data: buf.Bytes()})
		img = scaled // the thumb is scaled from the preview (cheaper, same look)
	}
	return out, nil
}

// hasAlpha reports whether an image has any non-opaque pixel. Decoders
// that cannot produce transparency (JPEG's YCbCr) have no Opaque method.
func hasAlpha(img image.Image) bool {
	o, ok := img.(interface{ Opaque() bool })
	return ok && !o.Opaque()
}

// scaleDown returns img scaled so its longest edge is at most maxEdge
// (never upscaled), as an NRGBA image.
func scaleDown(img image.Image, maxEdge int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= maxEdge && h <= maxEdge {
		if _, ok := img.(*image.NRGBA); ok {
			return img
		}
		dst := image.NewNRGBA(image.Rect(0, 0, w, h))
		draw.Copy(dst, image.Point{}, img, b, draw.Src, nil)
		return dst
	}
	if w >= h {
		h = max(1, (h*maxEdge+w/2)/w)
		w = maxEdge
	} else {
		w = max(1, (w*maxEdge+h/2)/h)
		h = maxEdge
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Src, nil)
	return dst
}

// orient applies an Exif orientation (1–8) so the pixels are upright.
func orient(img image.Image, o int) image.Image {
	if o <= 1 || o > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	ow, oh := w, h
	if o >= 5 {
		ow, oh = h, w // rotated by 90°
	}
	dst := image.NewNRGBA(image.Rect(0, 0, ow, oh))
	for y := range h {
		for x := range w {
			var dx, dy int
			switch o {
			case 2: // mirror horizontal
				dx, dy = w-1-x, y
			case 3: // rotate 180
				dx, dy = w-1-x, h-1-y
			case 4: // mirror vertical
				dx, dy = x, h-1-y
			case 5: // mirror horizontal + rotate 270 CW (transpose)
				dx, dy = y, x
			case 6: // rotate 90 CW
				dx, dy = h-1-y, x
			case 7: // mirror horizontal + rotate 90 CW (transverse)
				dx, dy = h-1-y, w-1-x
			case 8: // rotate 270 CW
				dx, dy = y, w-1-x
			}
			dst.Set(dx, dy, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

// Exif orientation tag.
const tagOrientation = 0x0112

// Orientation returns the Exif orientation (1–8) recorded in a JPEG
// (APP1), WebP (EXIF chunk) or PNG (eXIf chunk) image, or 1 when there is
// none or it cannot be read.
func Orientation(b []byte) int {
	var tiff []byte
	switch {
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8}):
		tiff = jpegExif(b)
	case len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		tiff = webpExif(b)
	case bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G'}):
		tiff = pngExif(b)
	}
	if tiff == nil {
		return 1
	}
	return tiffOrientation(tiff)
}

// jpegExif returns the TIFF payload of the first APP1 Exif segment.
func jpegExif(b []byte) []byte {
	i := 2
	for i+4 <= len(b) && b[i] == 0xFF {
		marker := b[i+1]
		switch {
		case marker == 0xFF:
			i++
			continue
		case marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7):
			i += 2
			continue
		case marker == 0xDA || marker == 0xD9:
			return nil
		}
		n := int(binary.BigEndian.Uint16(b[i+2 : i+4]))
		if n < 2 || i+2+n > len(b) {
			return nil
		}
		seg := b[i+4 : i+2+n]
		if marker == 0xE1 && bytes.HasPrefix(seg, exifHeader) {
			return seg[len(exifHeader):]
		}
		i += 2 + n
	}
	return nil
}

func webpExif(b []byte) []byte {
	i := 12
	for i+8 <= len(b) {
		n := int(binary.LittleEndian.Uint32(b[i+4 : i+8]))
		if n < 0 || n > len(b)-i-8 {
			return nil
		}
		if string(b[i:i+4]) == "EXIF" {
			return bytes.TrimPrefix(b[i+8:i+8+n], exifHeader)
		}
		i += 8 + n + n%2
	}
	return nil
}

func pngExif(b []byte) []byte {
	i := 8
	for i+12 <= len(b) {
		n := int(binary.BigEndian.Uint32(b[i : i+4]))
		if n < 0 || n > len(b)-i-12 {
			return nil
		}
		if string(b[i+4:i+8]) == "eXIf" {
			return b[i+8 : i+8+n]
		}
		if string(b[i+4:i+8]) == "IDAT" {
			return nil
		}
		i += 12 + n
	}
	return nil
}

// tiffOrientation reads IFD0's orientation (a SHORT) from a TIFF block.
func tiffOrientation(t []byte) int {
	if len(t) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	off := int64(bo.Uint32(t[4:8]))
	if off < 8 || off+2 > int64(len(t)) {
		return 1
	}
	count := int64(bo.Uint16(t[off : off+2]))
	if off+2+count*12 > int64(len(t)) {
		return 1
	}
	for e := range count {
		at := off + 2 + e*12
		if bo.Uint16(t[at:at+2]) == tagOrientation && bo.Uint16(t[at+2:at+4]) == 3 { // SHORT
			if v := int(bo.Uint16(t[at+8 : at+10])); v >= 1 && v <= 8 {
				return v
			}
			return 1
		}
	}
	return 1
}

// OutboxRoutes queues preview rendering when a file becomes ready. The
// handler decides whether the file gets variants, so the route stays a
// pure mapping; the dedupe key makes replays harmless.
func OutboxRoutes(relay *outbox.Relay) {
	relay.On("file.ready", func(e outbox.Stored) []jobs.Spec {
		if e.AggregateID == nil {
			return nil
		}
		return []jobs.Spec{{Type: JobPreview, UserID: e.UserID, Payload: map[string]string{"file_id": e.AggregateID.String()},
			DedupeKey: JobPreview + ":" + e.AggregateID.String(), Priority: 120}}
	})
}

type previewTarget struct {
	status, scan, mime, purpose, area, key string
	size                                   int64
	owner                                  uuid.UUID
}

// preview renders and stores the variants of one file (worker, system
// scope). Idempotent: a file that is not ready, not clean, not a decodable
// image or already has both variants is left alone; a re-run after a
// partial failure fills in what is missing.
func (s *Service) preview(ctx context.Context, j jobs.Job) error {
	var p struct {
		FileID uuid.UUID `json:"file_id"`
	}
	if err := j.Decode(&p); err != nil {
		return err
	}
	var t previewTarget
	var have []string
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `select status, scan_status, coalesce(detected_mime, ''), purpose, storage_area, object_key, coalesce(size_bytes, 0), owner_user_id
			from files where id = $1`, p.FileID).Scan(&t.status, &t.scan, &t.mime, &t.purpose, &t.area, &t.key, &t.size, &t.owner); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `select variant from file_variants where file_id = $1`, p.FileID)
		if err != nil {
			return err
		}
		have, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if database.IsNoRows(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, ok := previewKinds[t.mime]; !ok || !previewPurposes[t.purpose] || t.status != "ready" ||
		(t.scan != filescan.ScanClean && t.scan != filescan.ScanSkipped) || len(have) == 2 {
		return nil
	}
	if t.size > s.Cfg.Storage.MaxUploadBytes {
		return jobs.Permanent(jobs.WithCode("preview_too_large", ErrImageTooLarge))
	}
	rc, err := s.Store.Open(ctx, storage.Area(t.area), t.key)
	if errors.Is(err, storage.ErrNotFound) {
		return jobs.Permanent(jobs.WithCode("file_missing", err))
	}
	if err != nil {
		return jobs.WithCode("storage_unavailable", err)
	}
	src, err := io.ReadAll(io.LimitReader(rc, s.Cfg.Storage.MaxUploadBytes+1))
	_ = rc.Close()
	if err != nil {
		return jobs.WithCode("storage_unavailable", err)
	}
	if int64(len(src)) > s.Cfg.Storage.MaxUploadBytes {
		return jobs.Permanent(jobs.WithCode("preview_too_large", ErrImageTooLarge))
	}
	variants, err := RenderVariants(src)
	if errors.Is(err, ErrImageTooLarge) {
		return jobs.Permanent(jobs.WithCode("preview_too_large", err))
	}
	if err != nil {
		// Sniffing accepted the file but Go's decoder cannot render it (an
		// unsupported JPEG mode, say): the original stays usable without
		// variants and clients fall back to it.
		slog.WarnContext(ctx, "preview rendering failed", slog.String("file_id", p.FileID.String()), slog.Any("error", err))
		return jobs.Permanent(jobs.WithCode("preview_decode_failed", err))
	}
	for _, v := range variants {
		if err := s.storeVariant(ctx, p.FileID, t, v); err != nil {
			return err
		}
	}
	return nil
}

// storeVariant writes one variant to storage (same area as the parent,
// fresh random key) and records it, replacing an earlier object.
func (s *Service) storeVariant(ctx context.Context, fileID uuid.UUID, t previewTarget, v VariantInfo) error {
	tmp, err := os.CreateTemp(s.TmpDir, "montra-variant-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(v.Data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	key := storage.NewKey()
	if err := s.Store.Put(ctx, storage.Area(t.area), key, tmp.Name(), v.ContentType); err != nil {
		return jobs.WithCode("storage_unavailable", err)
	}
	var previous *string
	err = s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `select object_key from file_variants where file_id = $1 and variant = $2`, fileID, v.Variant).Scan(&previous)
		if err != nil && !database.IsNoRows(err) {
			return err
		}
		_, err = tx.Exec(ctx, `insert into file_variants (file_id, variant, content_type, width, height, bytes, object_key) values ($1,$2,$3,$4,$5,$6,$7)
			on conflict (file_id, variant) do update set content_type = excluded.content_type, width = excluded.width, height = excluded.height,
			bytes = excluded.bytes, object_key = excluded.object_key, created_at = now()`, fileID, v.Variant, v.ContentType, v.Width, v.Height, len(v.Data), key)
		return err
	})
	if err != nil {
		_ = s.Store.Delete(ctx, storage.Area(t.area), key)
		return err
	}
	if s.Metrics != nil {
		s.Metrics.StorageBytes.WithLabelValues(t.area).Add(float64(len(v.Data)))
	}
	if previous != nil && *previous != key {
		if err := s.Store.Delete(ctx, storage.Area(t.area), *previous); err != nil && !errors.Is(err, storage.ErrDisabled) {
			slog.WarnContext(ctx, "stale variant object not deleted", slog.String("file_id", fileID.String()), slog.Any("error", err))
		}
	}
	return nil
}

// purgeVariants deletes a file's variant objects and rows (idempotent).
func (s *Service) purgeVariants(ctx context.Context, id uuid.UUID, area string) error {
	var keys []string
	err := s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `select object_key from file_variants where file_id = $1`, id)
		if err != nil {
			return err
		}
		keys, err = pgx.CollectRows(rows, pgx.RowTo[string])
		return err
	})
	if err != nil {
		return err
	}
	for _, k := range keys {
		if err := s.Store.Delete(ctx, storage.Area(area), k); err != nil && !errors.Is(err, storage.ErrDisabled) {
			return jobs.WithCode("storage_delete_failed", err)
		}
	}
	if len(keys) == 0 {
		return nil
	}
	return s.DB.WithSystemTx(ctx, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `delete from file_variants where file_id = $1`, id)
		return err
	})
}

// variantRow is a stored variant visible to the current RLS user.
type variantRow struct {
	ContentType string
	Width       int32
	Height      int32
	Bytes       int64
	ObjectKey   string
}

// getVariant loads a variant of a file the caller may see (nil when it is
// not rendered yet).
func getVariant(ctx context.Context, tx pgx.Tx, id uuid.UUID, variant string) (*variantRow, error) {
	var v variantRow
	err := tx.QueryRow(ctx, `select content_type, width, height, bytes, object_key from file_variants where file_id = $1 and variant = $2`, id, variant).
		Scan(&v.ContentType, &v.Width, &v.Height, &v.Bytes, &v.ObjectKey)
	if database.IsNoRows(err) {
		return nil, nil //nolint:nilnil // absent variant is a normal outcome
	}
	return &v, database.MapError(err)
}

// variantEligible reports whether a file can ever have variants.
func variantEligible(f *Row) bool {
	if f.ContentType == nil {
		return false
	}
	_, ok := previewKinds[*f.ContentType]
	return ok && previewPurposes[f.Purpose]
}

// previewTimeout bounds one rendering (a 50 MP image decodes in seconds).
const previewTimeout = 2 * time.Minute
