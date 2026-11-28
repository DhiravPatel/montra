import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import { API, envelope, errorBody, makeUser } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { pngFile, previewHandlers, UPLOAD_FILE, uploadHandlers } from '@/tests/receiptsFixtures';
import { findPageHeading, renderRoute } from '@/tests/render';
import { ITEM_HEADPHONES, makeItemDetail, makeWaitPreview } from '@/tests/thinkTwiceFixtures';

/*
 * An item's optional photo (purpose wishlist_photo): uploaded through the
 * files API (intent → bytes → complete) and sent as photo_file_id. The
 * server refuses a photo that still carries a location (422
 * UNSUPPORTED_MEDIA_TYPE, details[0].code location_metadata), explained in
 * words.
 */

function signedIn() {
  return makeUser({ onboarding_completed: true });
}

function addHandlers(posts: unknown[]) {
  return [
    http.get(`${API}/think-twice/wait-preview`, () =>
      HttpResponse.json(envelope(makeWaitPreview())),
    ),
    http.post(`${API}/think-twice/items`, async ({ request }) => {
      posts.push(await request.json());
      return HttpResponse.json(envelope(makeItemDetail()), { status: 201 });
    }),
    http.get(`${API}/think-twice/items/${ITEM_HEADPHONES}`, () =>
      HttpResponse.json(envelope(makeItemDetail())),
    ),
  ];
}

describe('Think Twice photo', () => {
  it('uploads the photo, previews it and sends its file with the item', async () => {
    const posts: unknown[] = [];
    const uploads = uploadHandlers();
    server.use(...uploads.handlers, ...previewHandlers(), ...addHandlers(posts));
    const user = userEvent.setup();
    const { container } = renderRoute('/think-twice/new', { user: signedIn() });
    await findPageHeading('Add to Think Twice');
    await user.type(await screen.findByLabelText('What do you want?'), 'Desk lamp');
    await user.type(screen.getByLabelText(/^Price/), '4500');

    await user.upload(screen.getByLabelText('Choose a photo'), pngFile('lamp.png'));
    expect(await screen.findByRole('img', { name: 'Photo of Desk lamp' })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Change photo' })).toBeInTheDocument();
    expect(uploads.log.intents).toHaveLength(1);
    expect(uploads.log.intents[0]).toMatchObject({ purpose: 'wishlist_photo' });
    expect(uploads.log.completes).toEqual([UPLOAD_FILE]);
    await expectNoAxeViolations(container);

    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]).toMatchObject({ name: 'Desk lamp', photo_file_id: UPLOAD_FILE });
  });

  it('explains a photo the server refuses because it still carries a location', async () => {
    const posts: unknown[] = [];
    const uploads = uploadHandlers();
    server.use(...uploads.handlers, ...addHandlers(posts));
    // The bytes are checked on upload: this photo still has its GPS position.
    server.use(
      http.put(`${API}/files/:fileId/content`, () =>
        HttpResponse.json(
          errorBody({
            code: 'UNSUPPORTED_MEDIA_TYPE',
            message: 'The image contains location data.',
            details: [
              {
                field: 'body',
                code: 'location_metadata',
                message: 'The image contains location data.',
              },
            ],
          }),
          { status: 422 },
        ),
      ),
    );
    const user = userEvent.setup();
    renderRoute('/think-twice/new', { user: signedIn() });
    await findPageHeading('Add to Think Twice');
    await user.type(await screen.findByLabelText('What do you want?'), 'Desk lamp');
    await user.type(screen.getByLabelText(/^Price/), '4500');

    await user.upload(screen.getByLabelText('Choose a photo'), pngFile('beach.png'));
    expect(
      await screen.findByText(
        'This photo still contains a location (GPS). Take a screenshot of it or remove the location in your photo app, then try again.',
      ),
    ).toBeInTheDocument();
    expect(screen.queryByText('The image contains location data.')).not.toBeInTheDocument();
    // No photo is set, and the item can still be added without one.
    expect(screen.getByRole('button', { name: 'Add a photo' })).toBeInTheDocument();
    expect(screen.queryByRole('img', { name: 'Photo of Desk lamp' })).not.toBeInTheDocument();
    expect(uploads.log.completes).toEqual([]);

    await user.click(screen.getByRole('button', { name: 'Add and start waiting' }));
    await waitFor(() => {
      expect(posts).toHaveLength(1);
    });
    expect(posts[0]).not.toHaveProperty('photo_file_id');
  });
});
