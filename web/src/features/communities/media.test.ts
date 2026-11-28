import { describe, expect, it } from 'vitest';
import { ApiError } from '@/shared/api/errors';
import { createTranslator } from '@/shared/i18n/translate';
import { makePost } from '@/tests/communitiesFixtures';
import { type ImageDraft, draftsToInput, imagesChanged } from './components/useImageDrafts';
import { fieldProblems } from './errors';
import {
  imageAlt,
  imageLabel,
  imageScanProblem,
  imageUploadErrorMessage,
  mediaRefusal,
  pickedImageProblem,
  splitImageProblems,
  withheldImageCount,
} from './media';

const t = createTranslator('en', 'en-IN');
const hi = createTranslator('hi', 'hi-IN');

const FILE_A = '0a0a0a0a-1111-4111-8111-00000000000a';
const FILE_B = '0b0b0b0b-1111-4111-8111-00000000000b';

function image(fileId: string, position: number, alt?: string) {
  return {
    file_id: fileId,
    position,
    content_type: 'image/png' as const,
    ...(alt === undefined ? {} : { alt_text: alt }),
  };
}

function draft(overrides: Partial<ImageDraft>): ImageDraft {
  return {
    key: crypto.randomUUID(),
    file: null,
    fileId: FILE_A,
    localSrc: null,
    state: 'ready',
    error: null,
    alt: '',
    altError: null,
    ...overrides,
  };
}

function apiError(
  status: number,
  code: ConstructorParameters<typeof ApiError>[0]['code'],
  details: ConstructorParameters<typeof ApiError>[0]['details'] = [],
) {
  return new ApiError({ status, code, message: 'English fallback.', details });
}

describe('community media helpers', () => {
  it('counts images moderators withheld, never for deleted posts', () => {
    expect(withheldImageCount(makePost({ images: [image(FILE_A, 0)], image_count: 1 }))).toBe(0);
    expect(withheldImageCount(makePost({ status: 'hidden', images: [], image_count: 3 }))).toBe(3);
    expect(
      withheldImageCount(
        makePost({ status: 'removed', images: [image(FILE_A, 0)], image_count: 2 }),
      ),
    ).toBe(1);
    expect(withheldImageCount(makePost({ status: 'deleted', images: [], image_count: 2 }))).toBe(0);
  });

  it('names images by position when they have no alt text', () => {
    expect(imageLabel(1, 3, t)).toBe('Image 2 of 3');
    expect(imageLabel(0, 1, t)).toBe('Image');
    expect(imageAlt(image(FILE_A, 0, '  Pie chart of my budget '), 0, 2, t)).toBe(
      'Pie chart of my budget',
    );
    expect(imageAlt(image(FILE_A, 0, '   '), 0, 2, t)).toBe('Image 1 of 2');
    expect(imageAlt(image(FILE_A, 2), 2, 3, hi)).not.toBe('Image 3 of 3');
  });

  it('refuses files that are not JPEG, PNG or WebP, or empty, before uploading', () => {
    expect(pickedImageProblem(new File(['x'], 'a.png', { type: 'image/png' }), t, 'en-IN')).toBe(
      null,
    );
    expect(
      pickedImageProblem(new File(['x'], 'scan.pdf', { type: 'application/pdf' }), t, 'en-IN'),
    ).toBe('Use a JPG, PNG or WebP image.');
    expect(
      pickedImageProblem(new File(['x'], 'photo.heic', { type: 'image/heic' }), t, 'en-IN'),
    ).toBe('Use a JPG, PNG or WebP image.');
    // Large photos are scaled down before upload, so only an empty file is refused here.
    expect(pickedImageProblem(new File([], 'empty.png', { type: 'image/png' }), t, 'en-IN')).toBe(
      t('receipts.upload.errors.empty'),
    );
  });

  it('explains an image that still carries a location, and other unsupported types', () => {
    const location = apiError(422, 'UNSUPPORTED_MEDIA_TYPE', [
      { message: 'Image has location.', code: 'location_metadata' },
    ]);
    expect(imageUploadErrorMessage(location, t, 'en-IN')).toMatch(
      /^This image still contains a location \(GPS\)\./u,
    );
    expect(imageUploadErrorMessage(location, hi, 'hi-IN')).toMatch(/लोकेशन/u);
    expect(imageUploadErrorMessage(apiError(415, 'UNSUPPORTED_MEDIA_TYPE'), t, 'en-IN')).toBe(
      'Use a JPG, PNG or WebP image.',
    );
  });

  it('finds the image a coded media refusal is about', () => {
    const invalid = apiError(422, 'DOMAIN_RULE_VIOLATION', [
      { message: 'Invalid.', code: 'media_file_invalid', params: { file_id: FILE_A } },
    ]);
    expect(mediaRefusal(invalid, t)).toEqual({
      fileId: FILE_A,
      message: 'One of the images can’t be used. Remove it and add it again.',
    });
    const processing = apiError(409, 'CONFLICT', [
      {
        message: 'Not ready.',
        code: 'media_not_ready',
        params: { file_id: FILE_B, status: 'processing' },
      },
    ]);
    expect(mediaRefusal(processing, t)?.fileId).toBe(FILE_B);
    expect(mediaRefusal(processing, t)?.message).toMatch(/hasn’t finished uploading/u);
    const inUse = apiError(409, 'CONFLICT', [
      { message: 'In use.', code: 'media_in_use', params: { file_id: FILE_A } },
    ]);
    expect(mediaRefusal(inUse, t)?.message).toMatch(/already on another post/u);
    expect(mediaRefusal(apiError(409, 'CONFLICT', [{ message: 'x', code: 'other' }]), t)).toBe(
      null,
    );
  });

  it('maps malware-scan refusals to the image and to the tile', () => {
    const scan = (code: string) =>
      apiError(409, 'CONFLICT', [{ message: 'Not clean.', code, params: { file_id: FILE_A } }]);
    expect(mediaRefusal(scan('file_scan_pending'), t)).toEqual({
      fileId: FILE_A,
      message: 'Still checking this image for safety; try again in a moment.',
    });
    expect(mediaRefusal(scan('file_infected'), t)?.message).toBe(
      'This image was blocked because it contains malware. Remove it and upload a different one.',
    );
    expect(mediaRefusal(scan('file_scan_failed'), hi)?.message).toMatch(/जाँच/u);
    expect(imageScanProblem(scan('file_infected'), t)).toEqual({
      message: 'Blocked for safety',
      retry: false,
    });
    expect(imageScanProblem(scan('file_scan_pending'), t)?.retry).toBe(true);
    expect(imageScanProblem(apiError(500, 'INTERNAL_ERROR'), t)).toBeNull();
  });

  it('puts image field problems on the images they are about', () => {
    const error = apiError(422, 'VALIDATION_ERROR', [
      { field: 'body.images', message: 'Too many.', code: 'too_many', params: { max: '4' } },
      { field: 'body.images[1].file_id', message: 'Dup.', code: 'duplicate_image' },
      {
        field: 'body.images[0].alt_text',
        message: 'Too long.',
        code: 'too_long',
        params: { max: '300' },
      },
      { field: 'body.images[2].alt_text', message: 'Secret.', code: 'contains_secret' },
      { field: 'body.title', message: 'Required.', code: 'required' },
    ]);
    const { images, others } = splitImageProblems(fieldProblems(error, t), t);
    expect(images.list).toBe('Add up to 4 images.');
    expect(images.files).toEqual({ 1: 'This image is already in the post.' });
    expect(images.alts[0]).toMatch(/300/u);
    expect(images.alts[2]).toBeTruthy();
    expect(others.map((problem) => problem.field)).toEqual(['title']);
  });

  it('sends ready images in order with trimmed alt text, and spots changes', () => {
    const input = draftsToInput([
      draft({ fileId: FILE_B, alt: '  Rent receipt ' }),
      draft({ fileId: null, state: 'uploading' }),
      draft({ fileId: FILE_A, alt: '   ' }),
    ]);
    expect(input).toEqual([{ file_id: FILE_B, alt_text: 'Rent receipt' }, { file_id: FILE_A }]);

    const initial = [image(FILE_A, 1), image(FILE_B, 0, 'Rent receipt')];
    expect(imagesChanged(initial, input)).toBe(false);
    expect(imagesChanged(initial, [...input].reverse())).toBe(true);
    expect(imagesChanged(initial, [input[0] ?? { file_id: FILE_B }])).toBe(true);
    expect(imagesChanged(initial, [{ file_id: FILE_B }, { file_id: FILE_A }])).toBe(true);
    expect(imagesChanged([], [])).toBe(false);
  });
});
