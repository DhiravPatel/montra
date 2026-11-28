import { useQuery } from '@tanstack/react-query';
import { api } from '@/shared/api/client';
import { isApiError } from '@/shared/api/errors';
import { apiData } from '@/shared/api/request';
import { detailParam, domainRuleCode } from '@/shared/finance/domainErrors';
import { type FileVariant, loadFilePreview } from '@/shared/files/preview';
import { filePolicies } from '@/shared/files/upload';
import { fileProblem, fileProblemMessage, uploadErrorMessage } from '@/shared/files/uploadChecks';
import type { MessageKey, Translate } from '@/shared/i18n/types';
import { conflictCode, type FieldProblem } from './errors';
import { communitiesKeys } from './keys';
import type { Post, PostInput } from './types';

/*
 * Images on community posts (STOR-010): up to four per post, uploaded with
 * the `community_media` purpose (JPEG, PNG or WebP; never with a location),
 * each with optional alt text. Images are private files: they are read
 * through a short-lived signed link and shown as `data:` URLs (the CSP
 * allows no storage origin).
 */

export const MAX_POST_IMAGES = 4;
/** Longest alt text the API accepts (characters). */
export const ALT_TEXT_MAX = 300;
export const MEDIA_POLICY = filePolicies.community_media;

export type PostImage = Post['images'][number];
export type PostImageInput = NonNullable<PostInput['images']>[number];

/**
 * A post image as a `data:` URL, cached for the session (the same image is
 * never fetched twice). Grids ask for the `thumb` variant and tiles and the
 * lightbox for `preview`; the server serves the original while a variant is
 * not rendered yet.
 */
export function useCommunityImage(
  fileId: string,
  enabled = true,
  variant: FileVariant = 'preview',
) {
  return useQuery({
    queryKey: communitiesKeys.imageVariant(fileId, variant),
    queryFn: ({ signal }) => loadFilePreview(fileId, signal, variant),
    enabled,
    staleTime: Number.POSITIVE_INFINITY,
    refetchOnWindowFocus: false,
  });
}

/** Deletes an upload that never became part of a post (best effort; the caller ignores failures). */
export function deleteUnusedUpload(fileId: string) {
  return apiData(api.DELETE('/files/{fileId}', { params: { path: { fileId } } }));
}

/** Images on the post that moderators withheld from the viewer (hidden or removed post). */
export function withheldImageCount(post: Pick<Post, 'images' | 'image_count' | 'status'>): number {
  if (post.status === 'deleted') return 0;
  return Math.max(0, post.image_count - post.images.length);
}

/** "Image 2 of 3" (or "Image" for a single one): the name of an image without alt text. */
export function imageLabel(index: number, count: number, t: Translate): string {
  return count > 1
    ? t('communities.media.imageOf', { number: index + 1, count })
    : t('communities.media.image');
}

/** "image 2 of 3" (or "the image"), for use inside a sentence. */
export function imageRef(index: number, count: number, t: Translate): string {
  return count > 1
    ? t('communities.media.ref', { number: index + 1, count })
    : t('communities.media.refSingle');
}

/** The image's alt text, or its position when the author gave none. */
export function imageAlt(
  image: Pick<PostImage, 'alt_text'>,
  index: number,
  count: number,
  t: Translate,
): string {
  return image.alt_text?.trim() || imageLabel(index, count, t);
}

/** Why a picked file can't be added, before any request (null when it can be uploaded). */
export function pickedImageProblem(file: File, t: Translate, locale: string): string | null {
  const problem = fileProblem(file, 'community_media');
  if (!problem) return null;
  return problem === 'type'
    ? t('communities.media.errors.type')
    : fileProblemMessage(problem, 'community_media', t, locale);
}

/** Why an image upload was refused, in the interface language. */
export function imageUploadErrorMessage(error: unknown, t: Translate, locale: string): string {
  if (isApiError(error) && error.code === 'UNSUPPORTED_MEDIA_TYPE') {
    return error.details.some((detail) => detail.code === 'location_metadata')
      ? t('communities.media.errors.location')
      : t('communities.media.errors.type');
  }
  return uploadErrorMessage(error, t, locale);
}

/** Coded media refusals on create/edit that name the image (`params.file_id`). */
const mediaRules: Readonly<Record<string, MessageKey>> = {
  media_file_invalid: 'communities.media.errors.invalid',
  media_not_ready: 'communities.media.errors.notReady',
  media_in_use: 'communities.media.errors.inUse',
  // Malware scanning: the file is still being checked, was quarantined, or could not be checked.
  file_scan_pending: 'communities.media.errors.scanPending',
  file_infected: 'communities.media.errors.infected',
  file_scan_failed: 'communities.media.errors.scanFailed',
};

const tileScanMessages: Readonly<Record<string, MessageKey>> = {
  file_scan_pending: 'communities.media.tileScanPending',
  file_infected: 'communities.media.tileBlocked',
  file_scan_failed: 'communities.media.tileScanFailed',
};

/**
 * Why an image on a post can't be shown, when its file is not clean (409
 * file_scan_pending / file_infected / file_scan_failed from its link); null
 * for any other failure. `retry` is false for a blocked (infected) file.
 */
export function imageScanProblem(
  error: unknown,
  t: Translate,
): { message: string; retry: boolean } | null {
  const code = conflictCode(error);
  const key = code ? tileScanMessages[code] : undefined;
  if (!code || !key) return null;
  return { message: t(key), retry: code !== 'file_infected' };
}

/** The image a coded media refusal is about, with its sentence; null for anything else. */
export function mediaRefusal(
  error: unknown,
  t: Translate,
): { fileId: string | null; message: string } | null {
  const rule = domainRuleCode(error);
  const code = rule?.code ?? conflictCode(error);
  const key = code ? mediaRules[code] : undefined;
  if (!code || !key) return null;
  let params: unknown = rule?.params;
  if (!rule && isApiError(error)) params = error.details.find((item) => item.code)?.params;
  return { fileId: detailParam(params, 'file_id'), message: t(key) };
}

export interface ImageFieldProblems {
  /** About the list as a whole (e.g. too many images). */
  list: string | null;
  /** By the image's position in the request. */
  files: Record<number, string>;
  alts: Record<number, string>;
}

const IMAGE_FIELD = /^images(?:\[(\d+)\]|\.(\d+))\.(file_id|alt_text)$/u;

/**
 * Takes the image problems out of a VALIDATION_ERROR (`images`,
 * `images[i].file_id`, `images[i].alt_text`) and returns them with the
 * problems that are about other fields.
 */
export function splitImageProblems(
  problems: readonly FieldProblem[],
  t: Translate,
): { images: ImageFieldProblems; others: FieldProblem[] } {
  const images: ImageFieldProblems = { list: null, files: {}, alts: {} };
  const others: FieldProblem[] = [];
  for (const problem of problems) {
    if (problem.field === 'images') {
      images.list ??=
        problem.code === 'too_many'
          ? t('communities.media.tooMany', { count: MAX_POST_IMAGES })
          : problem.message;
      continue;
    }
    const match = IMAGE_FIELD.exec(problem.field);
    if (!match) {
      others.push(problem);
      continue;
    }
    const index = Number(match[1] ?? match[2]);
    const target = match[3] === 'alt_text' ? images.alts : images.files;
    target[index] ??= problem.message;
  }
  return { images, others };
}
