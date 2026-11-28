import { api } from '@/shared/api/client';
import { networkError, toApiError } from '@/shared/api/errors';
import { apiData } from '@/shared/api/request';
import type { components } from '@/shared/api/schema';
import { isAbortError } from './uploadChecks';

export type FileAccess = components['schemas']['Access'];

/**
 * A rendered image variant: `thumb` (longest edge 256 px) for lists, grids
 * and avatars, `preview` (1024 px) for a page or a lightbox. The server
 * renders them after the upload is ready (the `files.preview` job) and,
 * while a variant is not there yet or the file never gets one, the link
 * serves the original instead (`Access.note`), so asking for a variant is
 * always safe.
 */
export type FileVariant = 'thumb' | 'preview';

/** A file ready to show: images as a `data:` URL, other files (PDF) as `src: null`. */
export interface FilePreview {
  contentType: string;
  src: string | null;
  /** What was served: the requested variant, or `original` when the server fell back. */
  variant: FileAccess['variant'];
}

function signalOption(signal?: AbortSignal) {
  return signal ? { signal } : {};
}

/**
 * A short-lived signed link to one of your files (authorization is checked
 * on every call); with `variant`, to its rendered thumb or preview when
 * available.
 */
export function fileAccess(
  fileId: string,
  signal?: AbortSignal,
  variant?: FileVariant,
): Promise<FileAccess> {
  return apiData(
    api.GET('/files/{fileId}/access', {
      params: { path: { fileId }, ...(variant ? { query: { variant } } : {}) },
      ...signalOption(signal),
    }),
  );
}

function readAsDataUrl(blob: Blob): Promise<string> {
  return new Promise((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => {
      if (typeof reader.result === 'string') resolve(reader.result);
      else reject(new Error('Unexpected preview data'));
    };
    reader.onerror = () => {
      reject(reader.error ?? new Error('Preview could not be read'));
    };
    reader.readAsDataURL(blob);
  });
}

/**
 * Downloads an image through its short-lived signed link and keeps it as a
 * `data:` URL: the app's Content-Security-Policy allows `data:` images but
 * not images from the storage origin. Nothing is written to disk or storage.
 */
export async function loadFilePreview(
  fileId: string,
  signal?: AbortSignal,
  variant?: FileVariant,
): Promise<FilePreview> {
  const access = await fileAccess(fileId, signal, variant);
  const contentType = access.content_type;
  const served = access.variant;
  if (!contentType.startsWith('image/')) return { contentType, src: null, variant: served };
  let response: Response;
  try {
    // The link is signed for this user and expires in minutes: no cookies or referrer needed.
    response = await fetch(access.url, {
      credentials: 'omit',
      referrerPolicy: 'no-referrer',
      ...signalOption(signal),
    });
  } catch (error) {
    if (isAbortError(error)) throw error;
    throw networkError(error);
  }
  if (!response.ok) throw toApiError(response, null);
  const bytes = await response.arrayBuffer();
  return {
    contentType,
    src: await readAsDataUrl(new Blob([bytes], { type: contentType })),
    variant: served,
  };
}
