import { useCallback, useEffect, useRef, useState } from 'react';
import { uploadFile } from '@/shared/files/upload';
import { wasStopped } from '@/shared/files/uploadChecks';
import { useI18n } from '@/shared/i18n/I18nContext';
import {
  deleteUnusedUpload,
  type ImageFieldProblems,
  imageUploadErrorMessage,
  MAX_POST_IMAGES,
  pickedImageProblem,
  type PostImage,
  type PostImageInput,
} from '../media';

export type ImageDraftState = 'uploading' | 'ready' | 'failed';

/** An image in the composer: already on the post, or picked here and uploaded straight away. */
export interface ImageDraft {
  key: string;
  /** The picked file (null for an image already on the post). */
  file: File | null;
  /** Set once the file is stored (always set for images already on the post). */
  fileId: string | null;
  /** The picked file as a `data:` URL for its thumbnail (null until read, and for images on the post). */
  localSrc: string | null;
  state: ImageDraftState;
  /** Why the upload or the image was refused. */
  error: string | null;
  alt: string;
  altError: string | null;
  width?: number | undefined;
  height?: number | undefined;
}

interface Ledger {
  alive: boolean;
  /** Uploads still running, by draft key. */
  controllers: Map<string, AbortController>;
  /** Files uploaded here that no post holds yet, by draft key (deleted if left behind). */
  unclaimed: Map<string, string>;
}

function readAsDataUrl(file: Blob): Promise<string | null> {
  return new Promise((resolve) => {
    const reader = new FileReader();
    reader.onload = () => {
      resolve(typeof reader.result === 'string' ? reader.result : null);
    };
    reader.onerror = () => {
      resolve(null);
    };
    reader.readAsDataURL(file);
  });
}

function fromPost(image: PostImage): ImageDraft {
  return {
    key: image.file_id,
    file: null,
    fileId: image.file_id,
    localSrc: null,
    state: 'ready',
    error: null,
    alt: image.alt_text ?? '',
    altError: null,
    width: image.width,
    height: image.height,
  };
}

/** The request's `images`: the stored images in order, with trimmed alt text when given. */
export function draftsToInput(drafts: readonly ImageDraft[]): PostImageInput[] {
  return drafts.flatMap((draft) => {
    if (draft.state !== 'ready' || !draft.fileId) return [];
    const alt = draft.alt.trim();
    return [{ file_id: draft.fileId, ...(alt ? { alt_text: alt } : {}) }];
  });
}

/** Whether `next` differs from the post's images (files, order or alt text). */
export function imagesChanged(
  initial: readonly PostImage[],
  next: readonly PostImageInput[],
): boolean {
  const before = [...initial].sort((a, b) => a.position - b.position);
  if (before.length !== next.length) return true;
  return before.some((image, index) => {
    const after = next[index];
    return (
      after?.file_id !== image.file_id || (after.alt_text ?? '') !== (image.alt_text?.trim() ?? '')
    );
  });
}

/**
 * The composer's images: picking uploads each image at once (purpose
 * `community_media`; photos are scaled down and lose their metadata first),
 * with its own state, error and retry. Up to four images, reorderable, each
 * with alt text. Uploads that never became part of a post are deleted when
 * they are removed or the form closes (best effort).
 */
export function useImageDrafts(initial: readonly PostImage[] = []) {
  const { t, formatLocale } = useI18n();
  const [drafts, setDrafts] = useState<ImageDraft[]>(() =>
    [...initial].sort((a, b) => a.position - b.position).map(fromPost),
  );
  const [rejected, setRejected] = useState<string[]>([]);
  const ledger = useRef<Ledger>({ alive: true, controllers: new Map(), unclaimed: new Map() });

  useEffect(() => {
    const current = ledger.current;
    current.alive = true;
    return () => {
      current.alive = false;
      for (const controller of current.controllers.values()) controller.abort();
      current.controllers.clear();
      for (const fileId of current.unclaimed.values()) {
        void deleteUnusedUpload(fileId).catch(() => undefined);
      }
      current.unclaimed.clear();
    };
  }, []);

  const patch = useCallback((key: string, changes: Partial<ImageDraft>) => {
    if (!ledger.current.alive) return;
    setDrafts((list) => list.map((item) => (item.key === key ? { ...item, ...changes } : item)));
  }, []);

  const upload = useCallback(
    async (key: string, file: File) => {
      const current = ledger.current;
      current.controllers.get(key)?.abort();
      const controller = new AbortController();
      current.controllers.set(key, controller);
      patch(key, { state: 'uploading', error: null });
      try {
        const record = await uploadFile(file, {
          purpose: 'community_media',
          signal: controller.signal,
        });
        if (controller.signal.aborted || !current.alive) {
          void deleteUnusedUpload(record.id).catch(() => undefined);
          return;
        }
        current.unclaimed.set(key, record.id);
        patch(key, { state: 'ready', fileId: record.id, error: null });
      } catch (error) {
        if (wasStopped(error, controller.signal)) return;
        patch(key, { state: 'failed', error: imageUploadErrorMessage(error, t, formatLocale) });
      } finally {
        if (current.controllers.get(key) === controller) current.controllers.delete(key);
      }
    },
    [patch, t, formatLocale],
  );

  /** Adds picked files (up to the limit); refused files are listed in `rejected`. */
  const add = (picked: readonly File[]) => {
    if (picked.length === 0) return;
    const problems: string[] = [];
    const added: ImageDraft[] = [];
    let room = MAX_POST_IMAGES - drafts.length;
    for (const file of picked) {
      const problem = pickedImageProblem(file, t, formatLocale);
      if (problem) {
        problems.push(t('communities.media.rejected', { name: file.name, reason: problem }));
      } else if (room <= 0) {
        problems.push(t('communities.media.tooMany', { count: MAX_POST_IMAGES }));
        break;
      } else {
        room -= 1;
        added.push({
          key: crypto.randomUUID(),
          file,
          fileId: null,
          localSrc: null,
          state: 'uploading',
          error: null,
          alt: '',
          altError: null,
        });
      }
    }
    setRejected(problems);
    if (added.length === 0) return;
    setDrafts((list) => [...list, ...added]);
    for (const draft of added) {
      const file = draft.file;
      if (!file) continue;
      void readAsDataUrl(file).then((src) => {
        if (src) patch(draft.key, { localSrc: src });
      });
      void upload(draft.key, file);
    }
  };

  const retry = (key: string) => {
    const draft = drafts.find((item) => item.key === key);
    if (draft?.file && draft.state === 'failed' && !draft.fileId) void upload(key, draft.file);
  };

  const remove = (key: string) => {
    const current = ledger.current;
    current.controllers.get(key)?.abort();
    current.controllers.delete(key);
    const fileId = current.unclaimed.get(key);
    if (fileId) {
      current.unclaimed.delete(key);
      void deleteUnusedUpload(fileId).catch(() => undefined);
    }
    setDrafts((list) => list.filter((item) => item.key !== key));
    setRejected([]);
  };

  const move = (key: string, offset: -1 | 1) => {
    setDrafts((list) => {
      const index = list.findIndex((item) => item.key === key);
      const target = index + offset;
      const a = list[index];
      const b = list[target];
      if (index < 0 || !a || !b) return list;
      const next = [...list];
      next[index] = b;
      next[target] = a;
      return next;
    });
  };

  const setAlt = (key: string, alt: string) => {
    patch(key, { alt, altError: null });
  };

  /** The post now holds every stored image: nothing is deleted when the form closes. */
  const claim = () => {
    ledger.current.unclaimed.clear();
  };

  /**
   * Shows the API's image problems on the images they are about. `sent`
   * lists the draft keys in the order the request listed them.
   */
  const showProblems = (problems: ImageFieldProblems, sent: readonly string[]) => {
    setDrafts((list) =>
      list.map((item) => {
        const index = sent.indexOf(item.key);
        if (index < 0) return item;
        const fileError = problems.files[index];
        const altError = problems.alts[index];
        return {
          ...item,
          ...(fileError ? { error: fileError } : {}),
          ...(altError ? { altError } : {}),
        };
      }),
    );
  };

  /** Marks the image holding `fileId` as refused (e.g. media_file_invalid). */
  const refuseFile = (fileId: string, message: string) => {
    setDrafts((list) =>
      list.map((item) => (item.fileId === fileId ? { ...item, error: message } : item)),
    );
  };

  /** Clears problems shown on images before a new attempt. */
  const clearProblems = () => {
    setDrafts((list) =>
      list.map((item) =>
        item.state === 'failed'
          ? { ...item, altError: null }
          : { ...item, error: null, altError: null },
      ),
    );
  };

  return {
    drafts,
    rejected,
    uploading: drafts.some((item) => item.state === 'uploading'),
    failed: drafts.some((item) => item.state === 'failed'),
    full: drafts.length >= MAX_POST_IMAGES,
    add,
    retry,
    remove,
    move,
    setAlt,
    claim,
    showProblems,
    refuseFile,
    clearProblems,
  };
}

export type ImageDrafts = ReturnType<typeof useImageDrafts>;
