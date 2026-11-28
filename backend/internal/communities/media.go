package communities

import (
	"context"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"montra/backend/internal/files"
	"montra/backend/internal/platform/apperr"
	"montra/backend/internal/platform/database"
	"montra/backend/internal/platform/filescan"
)

// Community media (STOR-010): images on posts. An image is a file the
// author uploaded with purpose community_media; community_post_media links
// it to one post, in order, with optional alt text. Who may read it follows
// the post (RLS app_files_community_read through
// montra.can_view_community_media); the API applies the same rule when it
// lists a post's images.

// MaxPostImages is how many images a post carries.
const MaxPostImages = 4

// maxAltText is the longest alt text, in characters.
const maxAltText = 300

// CommunityPostImageInput attaches one image to a post.
type CommunityPostImageInput struct {
	FileID  uuid.UUID `json:"file_id" doc:"A ready file you uploaded with purpose community_media, not attached to another post"`
	AltText string    `json:"alt_text,omitempty" maxLength:"300" doc:"What the image shows, read out by screen readers (optional but strongly encouraged; plain text)"`
}

// CommunityPostImageDTO is an image on a post. Read it with
// GET /files/{file_id}/access (a short-lived signed URL).
type CommunityPostImageDTO struct {
	FileID      uuid.UUID `json:"file_id" doc:"Read with GET /files/{file_id}/access"`
	Position    int       `json:"position" minimum:"1" maximum:"4" doc:"Order on the post, from 1"`
	AltText     *string   `json:"alt_text,omitempty" doc:"Absent when the author gave none"`
	ContentType string    `json:"content_type" enum:"image/jpeg,image/png,image/webp"`
	Width       *int32    `json:"width,omitempty"`
	Height      *int32    `json:"height,omitempty"`
}

type postImage struct {
	post uuid.UUID
	img  CommunityPostImageDTO
}

// postImages loads the ready images of the given posts, in order. The
// files' RLS shows each caller only the images they may read; callers then
// withhold moderated posts' images (imagesVisible).
func postImages(ctx context.Context, tx pgx.Tx, ids []uuid.UUID) (map[uuid.UUID][]CommunityPostImageDTO, error) {
	out := map[uuid.UUID][]CommunityPostImageDTO{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := tx.Query(ctx, `select m.post_id, m.file_id, m.position, m.alt_text, coalesce(f.detected_mime, 'image/jpeg'), f.image_width, f.image_height
		from community_post_media m join files f on f.id = m.file_id
		where m.post_id = any($1) and f.status = 'ready' order by m.post_id, m.position`, ids)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (postImage, error) {
		var x postImage
		var pos int16
		err := r.Scan(&x.post, &x.img.FileID, &pos, &x.img.AltText, &x.img.ContentType, &x.img.Width, &x.img.Height)
		x.img.Position = int(pos)
		return x, err
	})
	if err != nil {
		return nil, err
	}
	for _, x := range list {
		out[x.post] = append(out[x.post], x.img)
	}
	return out, nil
}

// imagesVisible applies the post-state rule to a post's images: published
// posts show them to everyone who sees the post; hidden posts to their
// author and moderators; removed posts to moderators only (like their text,
// which nobody else receives).
func imagesVisible(status string, mine, moderator bool) bool {
	switch status {
	case "published":
		return true
	case "hidden":
		return mine || moderator
	case "removed":
		return moderator
	}
	return false
}

// validateImages checks the images sent with a post: at most
// MaxPostImages, each file once, alt text cleaned. It returns the cleaned
// alt texts in order.
func validateImages(in []CommunityPostImageInput) ([]*string, error) {
	if len(in) > MaxPostImages {
		return nil, apperr.FieldCode("body.images", "too_many", "Add up to "+strconv.Itoa(MaxPostImages)+" images.",
			map[string]string{"max": strconv.Itoa(MaxPostImages)})
	}
	seen := map[uuid.UUID]bool{}
	alts := make([]*string, len(in))
	for i, img := range in {
		field := "body.images[" + strconv.Itoa(i) + "]"
		if seen[img.FileID] {
			return nil, apperr.FieldCode(field+".file_id", "duplicate_image", "Each image can be added once.", map[string]string{"index": strconv.Itoa(i)})
		}
		seen[img.FileID] = true
		alt, err := cleanField(field+".alt_text", img.AltText, 0, maxAltText)
		if err != nil {
			return nil, err
		}
		alts[i] = alt
	}
	return alts, nil
}

// setImages replaces a post's images with in (the author's own published
// post, inside the caller's transaction). Every file must be a ready
// community_media upload of the author that is not on another post. Images
// taken off the post are deleted (files.delete job).
func setImages(ctx context.Context, tx pgx.Tx, uid, communityID, postID uuid.UUID, in []CommunityPostImageInput) error {
	alts, err := validateImages(in)
	if err != nil {
		return err
	}
	current := map[uuid.UUID]bool{}
	rows, err := tx.Query(ctx, `select file_id from community_post_media where post_id = $1`, postID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		current[id] = true
	}
	keep := map[uuid.UUID]bool{}
	for _, img := range in {
		if err := checkImageFile(ctx, tx, uid, postID, img.FileID); err != nil {
			return err
		}
		keep[img.FileID] = true
	}
	if _, err := tx.Exec(ctx, `delete from community_post_media where post_id = $1`, postID); err != nil {
		return err
	}
	for i, img := range in {
		if _, err := tx.Exec(ctx, `insert into community_post_media (post_id, file_id, community_id, position, alt_text) values ($1,$2,$3,$4,$5)`,
			postID, img.FileID, communityID, i+1, alts[i]); err != nil {
			if database.IsUniqueViolation(err, "community_post_media_file_key") {
				return inUse(img.FileID, nil)
			}
			return err
		}
	}
	for id := range current {
		if !keep[id] {
			if err := deleteImageFile(ctx, tx, uid, id); err != nil {
				return err
			}
		}
	}
	return nil
}

func inUse(fileID uuid.UUID, postID *uuid.UUID) error {
	params := map[string]string{"file_id": fileID.String()}
	if postID != nil {
		params["post_id"] = postID.String()
	}
	return apperr.ConflictCode("media_in_use", "This image is already on another post. Upload it again to use it here.", params)
}

// checkImageFile verifies one image file for postID.
func checkImageFile(ctx context.Context, tx pgx.Tx, uid, postID, fileID uuid.UUID) error {
	var owner uuid.UUID
	var purpose, status string
	err := tx.QueryRow(ctx, `select owner_user_id, purpose, status from files where id = $1`, fileID).Scan(&owner, &purpose, &status)
	if database.IsNoRows(err) || (err == nil && (owner != uid || purpose != "community_media" || status == "deleting" || status == "deleted")) {
		return apperr.Rule("media_file_invalid", "Attach images you uploaded for a community post.", map[string]string{"file_id": fileID.String()})
	}
	if err != nil {
		return err
	}
	// Not attachable until the malware scan found it clean (scanning on):
	// 409 file_scan_pending (Retry-After), file_infected or file_scan_failed.
	if err := filescan.Gate(ctx, tx, fileID); err != nil {
		return err
	}
	if status != "ready" {
		return apperr.ConflictCode("media_not_ready", "This image has not finished uploading.", map[string]string{"file_id": fileID.String(), "status": status})
	}
	var on *uuid.UUID
	err = tx.QueryRow(ctx, `select post_id from community_post_media where file_id = $1`, fileID).Scan(&on)
	if err != nil && !database.IsNoRows(err) {
		return err
	}
	if on != nil && *on != postID {
		return inUse(fileID, on)
	}
	return nil
}

// deleteImageFile queues the durable deletion of one of the author's image
// files (files.delete), unless it is already on its way out.
func deleteImageFile(ctx context.Context, tx pgx.Tx, uid, fileID uuid.UUID) error {
	f, err := files.Get(ctx, tx, fileID)
	if e := apperr.From(err); e != nil && e.Code == apperr.CodeNotFound {
		return nil
	}
	if err != nil {
		return err
	}
	if f.OwnerID != uid || f.Status == "deleting" {
		return nil
	}
	return files.MarkDeleting(ctx, tx, f, uid)
}

// deletePostImages deletes every image of a post its author deletes.
func deletePostImages(ctx context.Context, tx pgx.Tx, uid, postID uuid.UUID) error {
	rows, err := tx.Query(ctx, `select file_id from community_post_media where post_id = $1`, postID)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := deleteImageFile(ctx, tx, uid, id); err != nil {
			return err
		}
	}
	return nil
}
