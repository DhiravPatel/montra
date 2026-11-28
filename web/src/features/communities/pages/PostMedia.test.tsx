import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import type { PostInput } from '@/features/communities/types';
import {
  COMMUNITY_ID,
  IMAGE_A,
  IMAGE_B,
  IMAGE_C,
  POST_ID,
  conflict,
  fieldError,
  makeCommunity,
  makePost,
  makePostDetail,
  makePostImage,
  makeReport,
  serveCommunity,
  servePost,
} from '@/tests/communitiesFixtures';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { pngFile, previewHandlers, uploadHandlers } from '@/tests/receiptsFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';

/*
 * Images on community posts (STOR-010): the composer and the edit form
 * (pick, upload, alt text, reorder, remove, limits and refusals), the feed
 * and the post page (grid, fallback names, withheld images, full view) and
 * the moderators' report queue.
 */

const signedIn = () => makeUser({ onboarding_completed: true });

async function openCommunity(options: { applyAccept?: boolean } = {}) {
  const user = userEvent.setup(options);
  const result = renderRoute(`/communities/${COMMUNITY_ID}`, { user: signedIn() });
  await findPageHeading('Frugal Living');
  return { user, ...result };
}

async function openPost(heading = 'How I paid off my bike loan') {
  const user = userEvent.setup();
  const result = renderRoute(`/posts/${POST_ID}`, { user: signedIn() });
  await findPageHeading(heading);
  return { user, ...result };
}

function imageInput() {
  return screen.getByLabelText(/^Add (more )?images$/u);
}

function imageItem(number: number, count: number) {
  const item = screen
    .getByRole('list', { name: `${String(count)} image${count === 1 ? '' : 's'} added` })
    .querySelectorAll('li')
    .item(number - 1);
  if (!(item instanceof HTMLElement)) throw new Error(`No image ${String(number)}`);
  return item;
}

/** Captures POST /communities/{id}/posts bodies and answers with the created post. */
function captureCreate(bodies: PostInput[], respond?: () => Response) {
  server.use(
    http.post(`${API}/communities/:id/posts`, async ({ request }) => {
      const body = (await request.json()) as PostInput;
      bodies.push(body);
      return (
        respond?.() ??
        HttpResponse.json(
          envelope(
            makePost({
              title: body.title,
              mine: true,
              images: (body.images ?? []).map((image, position) =>
                makePostImage(image.file_id, position, { alt_text: image.alt_text }),
              ),
              image_count: body.images?.length ?? 0,
            }),
          ),
          { status: 201 },
        )
      );
    }),
  );
}

describe('post images: composer', () => {
  it('uploads picked images, takes alt text, reorders and sends them in order', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    const uploads = uploadHandlers({ ids: [IMAGE_A, IMAGE_B] });
    server.use(...uploads.handlers, ...previewHandlers());
    const bodies: PostInput[] = [];
    captureCreate(bodies);
    const { user } = await openCommunity();
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.type(screen.getByLabelText('Title'), 'My budget this month');
    expect(screen.getByText(/Up to 4 images: JPG, PNG or WebP/u)).toBeInTheDocument();
    expect(screen.getByText('0 of 4 images added')).toBeInTheDocument();

    await user.upload(imageInput(), [pngFile('chart.png'), pngFile('receipt.png')]);
    const first = imageItem(1, 2);
    expect(within(first).getByText('Image 1 of 2')).toBeInTheDocument();
    await waitFor(() => {
      expect(within(imageItem(1, 2)).getByText(/Uploaded$/u)).toBeInTheDocument();
    });
    await waitFor(() => {
      expect(within(imageItem(2, 2)).getByText(/Uploaded$/u)).toBeInTheDocument();
    });
    expect(screen.getByText('2 of 4 images added')).toBeInTheDocument();
    // Thumbnails are read locally, never fetched.
    await waitFor(() => {
      expect(imageItem(1, 2).querySelector('img')?.getAttribute('src')).toMatch(/^data:image\//u);
    });
    expect(uploads.log.intents.map((intent) => intent.purpose)).toEqual([
      'community_media',
      'community_media',
    ]);

    // Alt text is encouraged, never required: an empty one shows a gentle prompt.
    await user.type(screen.getByLabelText(/^Alt text for image 1/u), 'Pie chart of my budget');
    expect(within(imageItem(1, 2)).queryByText(/has no description yet/u)).not.toBeInTheDocument();
    expect(within(imageItem(2, 2)).getByText(/has no description yet/u)).toBeInTheDocument();

    // Moving keeps keyboard focus on the moved image and announces where it went.
    await user.click(screen.getByRole('button', { name: 'Move image 2 earlier' }));
    expect(screen.getByText('Image moved to position 1 of 2.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Move image 1 later' })).toHaveFocus();
    expect(within(imageItem(1, 2)).getByText(/receipt\.png/u)).toBeInTheDocument();
    expect(screen.getByLabelText(/^Alt text for image 2/u)).toHaveValue('Pie chart of my budget');

    await user.click(screen.getByRole('button', { name: 'Post' }));
    expect(await screen.findByText('Posted')).toBeInTheDocument();
    const idOf = (name: string) => {
      const index = uploads.log.intents.findIndex((intent) => intent.filename === name);
      return [IMAGE_A, IMAGE_B][index];
    };
    expect(bodies[0]?.images).toEqual([
      { file_id: idOf('receipt.png') },
      { file_id: idOf('chart.png'), alt_text: 'Pie chart of my budget' },
    ]);
    // The post holds the uploads now: closing the composer deletes nothing.
    expect(uploads.log.deleted).toEqual([]);
  });

  it('takes at most four images and refuses other file types', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    const uploads = uploadHandlers({ ids: [IMAGE_A, IMAGE_B, IMAGE_C, POST_ID] });
    server.use(...uploads.handlers);
    const { user } = await openCommunity({ applyAccept: false });
    await user.click(screen.getByRole('button', { name: 'Write a post' }));

    await user.upload(imageInput(), [
      new File(['%PDF'], 'statement.pdf', { type: 'application/pdf' }),
      pngFile('one.png'),
    ]);
    expect(screen.getByText('Some images weren’t added')).toBeInTheDocument();
    expect(screen.getByText('statement.pdf: Use a JPG, PNG or WebP image.')).toBeInTheDocument();

    await user.upload(imageInput(), [
      pngFile('two.png'),
      pngFile('three.png'),
      pngFile('four.png'),
      pngFile('five.png'),
    ]);
    expect(screen.getByText('4 of 4 images added')).toBeInTheDocument();
    expect(screen.getByText('Add up to 4 images.')).toBeInTheDocument();
    // Full: there is no way to pick more.
    expect(screen.queryByLabelText(/^Add (more )?images$/u)).not.toBeInTheDocument();
    await waitFor(() => {
      expect(uploads.log.completes).toHaveLength(4);
    });
    expect(uploads.log.intents.map((intent) => intent.filename)).not.toContain('five.png');

    // Removing an uploaded image deletes the upload and makes room again.
    await user.click(screen.getByRole('button', { name: 'Remove image 4' }));
    expect(screen.getByText('Image 4 removed.')).toBeInTheDocument();
    expect(screen.getByText('3 of 4 images added')).toBeInTheDocument();
    expect(imageInput()).toBeInTheDocument();
    await waitFor(() => {
      expect(uploads.log.deleted).toHaveLength(1);
    });
  });

  it('explains an image that still has a location, retries it, and never blocks on alt text', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    const refused = uploadHandlers({
      refuse: {
        status: 422,
        code: 'UNSUPPORTED_MEDIA_TYPE',
        details: [{ message: 'The image contains location data.', code: 'location_metadata' }],
      },
    });
    server.use(...refused.handlers);
    const bodies: PostInput[] = [];
    captureCreate(bodies);
    const { user } = await openCommunity();
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.type(screen.getByLabelText('Title'), 'Market day');
    await user.upload(imageInput(), [pngFile('market.png')]);

    const item = imageItem(1, 1);
    expect(
      await within(item).findByText(/This image still contains a location \(GPS\)\./u),
    ).toBeInTheDocument();
    expect(within(item).getByText(/Not uploaded$/u)).toBeInTheDocument();

    // A failed image must be fixed (retried or removed) before posting.
    await user.click(screen.getByRole('button', { name: 'Post' }));
    expect(
      screen.getByText('Remove the images that didn’t upload, or try them again.'),
    ).toBeInTheDocument();
    expect(bodies).toHaveLength(0);

    // The person saved a copy without the location: retrying uploads it.
    const accepted = uploadHandlers({ ids: [IMAGE_A] });
    server.use(...accepted.handlers);
    await user.click(screen.getByRole('button', { name: 'Try uploading image 1 again' }));
    expect(await within(imageItem(1, 1)).findByText(/Uploaded$/u)).toBeInTheDocument();
    expect(within(imageItem(1, 1)).queryByText(/location/u)).not.toBeInTheDocument();

    // No alt text: posting still works.
    await user.click(screen.getByRole('button', { name: 'Post' }));
    expect(await screen.findByText('Posted')).toBeInTheDocument();
    expect(bodies[0]?.images).toEqual([{ file_id: IMAGE_A }]);
  });

  it('waits for uploads before posting and stops an upload that is removed', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    const uploads = uploadHandlers({ ids: [IMAGE_A], hold: true });
    server.use(...uploads.handlers);
    const { user } = await openCommunity();
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.type(screen.getByLabelText('Title'), 'Slow upload');
    await user.upload(imageInput(), [pngFile('slow.png')]);
    expect(await within(imageItem(1, 1)).findByText(/Uploading…$/u)).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Post' })).toBeDisabled();
    expect(
      screen.getByText('Images are still uploading. You can post once they’re done.'),
    ).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: 'Remove image 1' }));
    expect(screen.getByRole('button', { name: 'Post' })).toBeEnabled();
    expect(screen.queryByText(/still uploading/u)).not.toBeInTheDocument();
    expect(imageInput()).toHaveFocus();
  });

  it('shows the API’s image problems on the image they are about', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    server.use(...uploadHandlers({ ids: [IMAGE_A, IMAGE_B] }).handlers);
    const bodies: PostInput[] = [];
    let answer: () => Response = () =>
      HttpResponse.json(
        errorBody({
          code: 'VALIDATION_ERROR',
          message: 'The request could not be processed.',
          details: [
            {
              field: 'body.images[1].alt_text',
              message: 'Looks like a secret.',
              code: 'contains_secret',
            },
          ],
        }),
        { status: 422 },
      );
    captureCreate(bodies, () => answer());
    const { user } = await openCommunity();
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.type(screen.getByLabelText('Title'), 'Two photos');
    await user.upload(imageInput(), [pngFile('a.png'), pngFile('b.png')]);
    await waitFor(() => {
      expect(screen.getAllByText(/Uploaded$/u)).toHaveLength(2);
    });
    await user.type(screen.getByLabelText(/^Alt text for image 2/u), 'PIN 1234');
    await user.click(screen.getByRole('button', { name: 'Post' }));
    const alt = screen.getByLabelText(/^Alt text for image 2/u);
    await waitFor(() => {
      expect(alt).toHaveAttribute('aria-invalid', 'true');
    });
    expect(screen.getByLabelText(/^Alt text for image 1/u)).not.toHaveAttribute('aria-invalid');

    // A file still being scanned: the image is named and the form explains it.
    answer = () =>
      conflict('media_not_ready', 'Not ready.', { file_id: IMAGE_B, status: 'processing' });
    await user.clear(alt);
    await user.click(screen.getByRole('button', { name: 'Post' }));
    expect(
      await screen.findAllByText(
        'An image hasn’t finished uploading yet. Wait a moment, then try again.',
      ),
    ).not.toHaveLength(0);
    expect(bodies).toHaveLength(2);
  });

  it.each([
    {
      code: 'file_scan_pending',
      message: 'Still checking this image for safety; try again in a moment.',
      retryAfter: '5',
    },
    {
      code: 'file_infected',
      message:
        'This image was blocked because it contains malware. Remove it and upload a different one.',
    },
    {
      code: 'file_scan_failed',
      message: 'We couldn’t check this image. Remove it and upload it again.',
    },
  ])('explains a $code refusal on the image it is about', async ({ code, message, retryAfter }) => {
    serveCommunity(makeCommunity(), { posts: [] });
    server.use(...uploadHandlers({ ids: [IMAGE_A, IMAGE_B] }).handlers);
    const bodies: PostInput[] = [];
    captureCreate(bodies, () =>
      HttpResponse.json(
        errorBody({
          code: 'CONFLICT',
          message: 'Not clean.',
          details: [{ message: 'Not clean.', code, params: { file_id: IMAGE_B } }],
        }),
        { status: 409, headers: retryAfter ? { 'Retry-After': retryAfter } : {} },
      ),
    );
    const { user } = await openCommunity();
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.type(screen.getByLabelText('Title'), 'Checked photos');
    await user.upload(imageInput(), [pngFile('a.png'), pngFile('b.png')]);
    await waitFor(() => {
      expect(screen.getAllByText(/Uploaded$/u)).toHaveLength(2);
    });
    await user.click(screen.getByRole('button', { name: 'Post' }));
    await waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    const blamed = [imageItem(1, 2), imageItem(2, 2)].find((item) =>
      within(item).queryByText(message),
    );
    expect(blamed).toBeDefined();
    const other = [imageItem(1, 2), imageItem(2, 2)].find((item) => item !== blamed);
    expect(other && within(other).queryByText(message)).toBeNull();
    // The refused image is the one the API named (whichever position its upload landed in).
    const sent = bodies[0]?.images ?? [];
    const index = sent.findIndex((image) => image.file_id === IMAGE_B);
    expect(blamed).toBe(imageItem(index + 1, 2));
    expect(screen.getByRole('button', { name: 'Post' })).toBeEnabled();
  });

  it('refuses too many images from the API on the list as a whole', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    server.use(...uploadHandlers({ ids: [IMAGE_A] }).handlers);
    captureCreate([], () => fieldError('body.images', 'too_many', 'Too many.', { max: '4' }));
    const { user } = await openCommunity();
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.type(screen.getByLabelText('Title'), 'One photo');
    await user.upload(imageInput(), [pngFile('a.png')]);
    await within(imageItem(1, 1)).findByText(/Uploaded$/u);
    await user.click(screen.getByRole('button', { name: 'Post' }));
    expect(await screen.findByText('Add up to 4 images.')).toBeInTheDocument();
  });
});

describe('post images: feed and post page', () => {
  it('shows a post’s images in the feed with alt text or their position', async () => {
    server.use(...previewHandlers());
    serveCommunity(makeCommunity(), {
      posts: [
        makePost({
          images: [
            makePostImage(IMAGE_B, 1),
            makePostImage(IMAGE_A, 0, { alt_text: 'Pie chart of my budget' }),
          ],
          image_count: 2,
        }),
      ],
    });
    await openCommunity();
    const card = await screen.findByRole('article', { name: 'How I paid off my bike loan' });
    const gallery = within(card).getByRole('list', { name: '2 images' });
    const chart = await within(gallery).findByRole('img', { name: 'Pie chart of my budget' });
    expect(chart.getAttribute('src')).toMatch(/^data:image\/png;base64,/u);
    expect(chart).toHaveAttribute('width', '1200');
    expect(chart).toHaveAttribute('height', '900');
    expect(await within(gallery).findByRole('img', { name: 'Image 2 of 2' })).toBeInTheDocument();
    // Position order, whatever order the API listed them in.
    expect(
      within(gallery)
        .getAllByRole('img')
        .map((img) => img.getAttribute('alt')),
    ).toEqual(['Pie chart of my budget', 'Image 2 of 2']);
  });

  it('says how many images moderators withheld', async () => {
    serveCommunity(makeCommunity(), {
      posts: [
        makePost({ status: 'hidden', images: [], image_count: 3 }),
        makePost({
          id: IMAGE_C,
          title: 'Removed one',
          status: 'removed',
          images: [],
          image_count: 1,
        }),
      ],
    });
    await openCommunity();
    expect(await screen.findByText('3 images hidden by moderators')).toBeInTheDocument();
    expect(screen.getByText('1 image removed by moderators')).toBeInTheDocument();
    expect(screen.queryByRole('img')).not.toBeInTheDocument();
  });

  it('opens images full size: arrows move, Escape closes, focus returns', async () => {
    server.use(...previewHandlers());
    servePost(
      makePostDetail({
        images: [
          makePostImage(IMAGE_A, 0, { alt_text: 'Pie chart of my budget' }),
          makePostImage(IMAGE_B, 1),
          makePostImage(IMAGE_C, 2, { alt_text: 'Grocery receipt' }),
        ],
        image_count: 3,
      }),
    );
    const { user } = await openPost();
    const opener = await screen.findByRole('button', { name: 'View image 1 of 3 full size' });
    await user.click(opener);

    const dialog = await screen.findByRole('dialog', { name: 'Image 1 of 3' });
    expect(dialog).toHaveAccessibleDescription('Pie chart of my budget');
    expect(
      await within(dialog).findByRole('img', { name: 'Pie chart of my budget' }),
    ).toBeInTheDocument();
    expect(within(dialog).getByRole('button', { name: /Previous image/u })).toHaveAttribute(
      'aria-disabled',
      'true',
    );
    await waitFor(() => {
      expect(dialog).toContainElement(document.activeElement as HTMLElement | null);
    });

    await user.keyboard('{ArrowRight}');
    const second = screen.getByRole('dialog', { name: 'Image 2 of 3' });
    expect(second).toHaveAccessibleDescription('The author didn’t describe this image.');
    expect(await within(second).findByRole('img', { name: 'Image 2 of 3' })).toBeInTheDocument();

    await user.click(within(second).getByRole('button', { name: /Next image/u }));
    expect(screen.getByRole('dialog', { name: 'Image 3 of 3' })).toHaveAccessibleDescription(
      'Grocery receipt',
    );
    const next = screen.getByRole('button', { name: /Next image/u });
    expect(next).toHaveAttribute('aria-disabled', 'true');
    // At the last image the button stays focused (and does nothing).
    expect(next).toHaveFocus();
    await user.click(next);
    expect(screen.getByRole('dialog', { name: 'Image 3 of 3' })).toBeInTheDocument();
    await user.keyboard('{ArrowLeft}');
    expect(screen.getByRole('dialog', { name: 'Image 2 of 3' })).toBeInTheDocument();

    await user.keyboard('{Escape}');
    await waitFor(() => {
      expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    });
    // Focus goes back to the image shown last.
    expect(screen.getByRole('button', { name: 'View image 2 of 3 full size' })).toHaveFocus();
  });

  it.each([
    { code: 'file_scan_pending', text: 'Still being checked for safety', retry: true },
    { code: 'file_infected', text: 'Blocked for safety', retry: false },
    { code: 'file_scan_failed', text: 'Couldn’t be checked for safety', retry: true },
  ])(
    'says why an image that is not clean ($code) cannot be shown',
    async ({ code, text, retry }) => {
      server.use(
        http.get(`${API}/files/:fileId/access`, () =>
          HttpResponse.json(
            errorBody({
              code: 'CONFLICT',
              message: 'Not clean.',
              details: [{ message: 'Not clean.', code, params: { file_id: IMAGE_A } }],
            }),
            { status: 409 },
          ),
        ),
      );
      servePost(makePostDetail({ images: [makePostImage(IMAGE_A, 0)], image_count: 1 }));
      await openPost();
      expect(await screen.findByText(text)).toBeInTheDocument();
      expect(screen.queryByRole('img')).not.toBeInTheDocument();
      expect(Boolean(screen.queryByRole('button', { name: 'Load the image again' }))).toBe(retry);
    },
  );

  it('retries an image that could not be loaded', async () => {
    let failing = true;
    server.use(
      http.get(`${API}/files/:fileId/access`, () =>
        failing
          ? HttpResponse.json(errorBody({ code: 'INTERNAL_ERROR', message: 'Oops.' }), {
              status: 500,
            })
          : undefined,
      ),
      ...previewHandlers(),
    );
    servePost(makePostDetail({ images: [makePostImage(IMAGE_A, 0)], image_count: 1 }));
    const { user } = await openPost();
    expect(await screen.findByText('Couldn’t load')).toBeInTheDocument();
    failing = false;
    await user.click(screen.getByRole('button', { name: 'Load the image again' }));
    const img = await screen.findByRole('img', { name: 'Image' });
    expect(img.getAttribute('src')).toMatch(/^data:image\//u);
  });

  it('labels images moderators see on hidden and removed posts', async () => {
    server.use(...previewHandlers());
    servePost(
      makePostDetail({
        status: 'removed',
        removed_reason: 'spam',
        images: [makePostImage(IMAGE_A, 0), makePostImage(IMAGE_B, 1)],
        image_count: 2,
      }),
      makeCommunity({ my_role: 'moderator' }),
    );
    await openPost();
    expect(
      screen.getByText('Removed by moderators: only moderators can see these images.'),
    ).toBeInTheDocument();
    expect(await screen.findByRole('img', { name: 'Image 1 of 2' })).toBeInTheDocument();
    expect(screen.queryByText(/removed by moderators$/u)).not.toBeInTheDocument();
  });

  it('tells the author of a hidden post who can still see its images', async () => {
    server.use(...previewHandlers());
    servePost(
      makePostDetail({
        status: 'hidden',
        mine: true,
        images: [makePostImage(IMAGE_A, 0)],
        image_count: 1,
      }),
    );
    await openPost();
    expect(
      screen.getByText('Hidden by moderators: only you and the moderators can see this image.'),
    ).toBeInTheDocument();
  });

  it('edits a post’s images: alt text, order and removal replace the list', async () => {
    server.use(...previewHandlers());
    const state = servePost(
      makePostDetail({
        mine: true,
        images: [
          makePostImage(IMAGE_A, 0, { alt_text: 'Chart' }),
          makePostImage(IMAGE_B, 1),
          makePostImage(IMAGE_C, 2),
        ],
        image_count: 3,
      }),
    );
    const bodies: PostInput[] = [];
    server.use(
      http.patch(`${API}/posts/:id`, async ({ request }) => {
        const body = (await request.json()) as PostInput;
        bodies.push(body);
        const images =
          body.images?.map((image, position) =>
            makePostImage(image.file_id, position, { alt_text: image.alt_text }),
          ) ?? state.post.images;
        state.post = { ...state.post, images, image_count: images.length };
        return HttpResponse.json(envelope(makePost({ ...state.post })));
      }),
    );
    const { user } = await openPost();

    // Saving without touching the images leaves them out of the request.
    await user.click(screen.getByRole('button', { name: 'Edit post' }));
    expect(screen.getByText('3 of 4 images added')).toBeInTheDocument();
    expect(screen.getByLabelText(/^Alt text for image 1/u)).toHaveValue('Chart');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(bodies).toHaveLength(1);
    });
    expect(bodies[0]).not.toHaveProperty('images');

    await user.click(await screen.findByRole('button', { name: 'Edit post' }));
    await user.click(screen.getByRole('button', { name: 'Remove image 2' }));
    await user.click(screen.getByRole('button', { name: 'Move image 2 earlier' }));
    await user.type(screen.getByLabelText(/^Alt text for image 1/u), 'Receipt');
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(bodies).toHaveLength(2);
    });
    expect(bodies[1]?.images).toEqual([
      { file_id: IMAGE_C, alt_text: 'Receipt' },
      { file_id: IMAGE_A, alt_text: 'Chart' },
    ]);
    expect(await screen.findByRole('img', { name: 'Receipt' })).toBeInTheDocument();

    // Removing every image sends an empty list.
    await user.click(await screen.findByRole('button', { name: 'Edit post' }));
    await user.click(screen.getByRole('button', { name: 'Remove image 2' }));
    await user.click(screen.getByRole('button', { name: 'Remove image 1' }));
    await user.click(screen.getByRole('button', { name: 'Save changes' }));
    await waitFor(() => {
      expect(bodies).toHaveLength(3);
    });
    expect(bodies[2]?.images).toEqual([]);
    await waitFor(() => {
      expect(screen.queryByRole('list', { name: /images?$/u })).not.toBeInTheDocument();
    });
  });
});

describe('post images: moderators’ reports', () => {
  it('shows a reported post’s images in the report queue', async () => {
    server.use(...previewHandlers());
    serveCommunity(makeCommunity({ my_role: 'moderator' }), { posts: [] });
    server.use(
      http.get(`${API}/communities/:id/moderation/reports`, () =>
        HttpResponse.json(
          envelope([
            makeReport({
              images: [
                { file_id: IMAGE_B, position: 1 },
                { file_id: IMAGE_A, position: 0, alt_text: 'Course flyer' },
              ],
            }),
          ]),
        ),
      ),
      http.get(`${API}/communities/:id/moderation/actions`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/communities/:id/moderation/appeals`, () => HttpResponse.json(envelope([]))),
    );
    const user = userEvent.setup();
    renderRoute(`/communities/${COMMUNITY_ID}/moderation`, { user: signedIn() });
    await findPageHeading('Community moderation');
    const reports = screen.getByRole('region', { name: 'Reports' });
    const gallery = await within(reports).findByRole('list', {
      name: '2 images in the reported post',
    });
    expect(await within(gallery).findByRole('img', { name: 'Course flyer' })).toBeInTheDocument();
    expect(await within(gallery).findByRole('img', { name: 'Image 2 of 2' })).toBeInTheDocument();
    await user.click(within(gallery).getByRole('button', { name: 'View image 1 of 2 full size' }));
    expect(await screen.findByRole('dialog', { name: 'Image 1 of 2' })).toBeInTheDocument();
  });
});
