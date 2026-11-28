import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { expectNoAxeViolations } from '@/tests/axe';
import {
  COMMUNITY_ID,
  IMAGE_A,
  IMAGE_B,
  IMAGE_C,
  POST_ID,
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

/* Accessibility of images on community posts (STOR-010): composer, grid, full view and reports. */

const signedIn = () => makeUser({ onboarding_completed: true });

describe('community post images accessibility', () => {
  it('composer with uploaded, failed and undescribed images', async () => {
    serveCommunity(makeCommunity(), { posts: [] });
    server.use(...uploadHandlers({ ids: [IMAGE_A] }).handlers);
    const user = userEvent.setup();
    renderRoute(`/communities/${COMMUNITY_ID}`, { user: signedIn() });
    await findPageHeading('Frugal Living');
    await user.click(screen.getByRole('button', { name: 'Write a post' }));
    await user.upload(screen.getByLabelText('Add images'), [pngFile('chart.png')]);
    await screen.findByText(/Uploaded$/u);
    await user.type(screen.getByLabelText(/^Alt text for image 1/u), 'Pie chart of my budget');
    server.use(
      http.post(`${API}/files/upload-intent`, () =>
        HttpResponse.json(
          errorBody({
            code: 'UNSUPPORTED_MEDIA_TYPE',
            message: 'Location.',
            details: [{ message: 'Location.', code: 'location_metadata' }],
          }),
          { status: 422 },
        ),
      ),
    );
    await user.upload(screen.getByLabelText('Add more images'), [pngFile('market.png')]);
    await screen.findByText(/still contains a location/u);
    await expectNoAxeViolations();
  });

  it('post page with images, a withheld notice and the full view', async () => {
    server.use(...previewHandlers());
    servePost(
      makePostDetail({
        status: 'hidden',
        mine: true,
        images: [
          makePostImage(IMAGE_A, 0, { alt_text: 'Pie chart of my budget' }),
          makePostImage(IMAGE_B, 1),
          makePostImage(IMAGE_C, 2),
        ],
        image_count: 3,
      }),
    );
    const user = userEvent.setup();
    renderRoute(`/posts/${POST_ID}`, { user: signedIn() });
    await findPageHeading('How I paid off my bike loan');
    await screen.findByRole('img', { name: 'Image 3 of 3' });
    await expectNoAxeViolations();

    await user.click(screen.getByRole('button', { name: 'View image 1 of 3 full size' }));
    const dialog = await screen.findByRole('dialog', { name: 'Image 1 of 3' });
    await within(dialog).findByRole('img', { name: 'Pie chart of my budget' });
    await expectNoAxeViolations(dialog);
  });

  it('feed with withheld images and the report queue with images', async () => {
    server.use(...previewHandlers());
    serveCommunity(makeCommunity({ my_role: 'moderator' }), {
      posts: [
        makePost({ images: [makePostImage(IMAGE_A, 0)], image_count: 1 }),
        makePost({ id: IMAGE_C, title: 'Hidden', status: 'hidden', images: [], image_count: 2 }),
      ],
    });
    const view = renderRoute(`/communities/${COMMUNITY_ID}`, { user: signedIn() });
    await findPageHeading('Frugal Living');
    await screen.findByText('2 images hidden by moderators');
    await screen.findByRole('img', { name: 'Image' });
    await expectNoAxeViolations();

    server.use(
      http.get(`${API}/communities/:id/moderation/reports`, () =>
        HttpResponse.json(
          envelope([
            makeReport({
              images: [
                { file_id: IMAGE_A, position: 0, alt_text: 'Course flyer' },
                { file_id: IMAGE_B, position: 1 },
              ],
            }),
          ]),
        ),
      ),
      http.get(`${API}/communities/:id/moderation/actions`, () => HttpResponse.json(envelope([]))),
      http.get(`${API}/communities/:id/moderation/appeals`, () => HttpResponse.json(envelope([]))),
    );
    await view.router.navigate(`/communities/${COMMUNITY_ID}/moderation`);
    await findPageHeading('Community moderation');
    await screen.findByRole('img', { name: 'Course flyer' });
    await waitFor(() => {
      expect(screen.getAllByRole('img')).toHaveLength(2);
    });
    await expectNoAxeViolations();
  });
});
