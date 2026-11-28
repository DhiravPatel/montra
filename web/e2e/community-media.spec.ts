import type { Page } from '@playwright/test';
import { test as base, expect } from './support/test';
import { apiResponse, openPeerPage, runStamp } from './support/community';
import { receiptPng } from './support/files';
import { api, newUser, pageHeading } from './support/session';

/**
 * Images on community posts (STOR-010) against the local Go API: A posts
 * with a small PNG and alt text; B, another member, sees the image (loaded
 * through its short-lived link and shown as a `data:` URL, as the CSP
 * requires). B owns the community and moderates it: once B removes the
 * post, A sees "removed by moderators" instead of the image, while B (the
 * moderator) still sees it labelled; B restores it, A deletes it and B can
 * no longer read the image. `page` is A; `peer` is B in a separate browser
 * context on the same device.
 * Run with: pnpm exec playwright test e2e/community-media.spec.ts
 */
const test = base.extend<{ peer: Page }>({
  peer: async ({ browser }, provide, testInfo) => {
    const peer = await openPeerPage(browser, testInfo);
    await provide(peer);
    await peer.context().close();
  },
});

interface FeedPost {
  id: string;
  title: string;
  image_count: number;
  images: { file_id: string; alt_text?: string }[];
}

test('a post with an image and alt text, seen by another member, hidden once removed', async ({
  page,
  peer,
}) => {
  test.setTimeout(240_000);
  const stamp = runStamp();
  await newUser(page, 'r9cm', { name: 'Asha Owner' });
  await newUser(peer, 'r9cm', { name: 'Ravi Member' });
  // Setup: a public community B owns (and moderates) and A has joined.
  const community = await api<{ id: string; name: string }>(peer, 'POST', '/communities', {
    name: `E2E Photos ${stamp}`,
    visibility: 'public',
    description: 'Showing how we budget.',
  });
  await api(page, 'POST', `/communities/${community.id}/join`);

  // A writes a post with one image and describes it.
  const title = `My grocery haul ${stamp}`;
  const alt = `Receipt for groceries ${stamp}`;
  await page.goto(`/communities/${community.id}`);
  await expect(pageHeading(page, community.name)).toBeVisible();
  await page.getByRole('button', { name: 'Write a post' }).click();
  await page.getByLabel('Title').fill(title);
  await page.getByLabel(/^Details/).fill('Planned meals for the week.');
  await page.getByLabel('Add images').setInputFiles(receiptPng('groceries.png', stamp));
  const images = page.getByRole('list', { name: '1 image added' });
  await expect(images.getByText(/groceries\.png/)).toBeVisible();
  await expect(images.getByText(/Uploaded$/)).toBeVisible({ timeout: 30_000 });
  // No description yet: a gentle prompt, never a blocker.
  await expect(images.getByText(/This image has no description yet/)).toBeVisible();
  await images.getByLabel(/^Alt text for image 1/).fill(alt);
  await expect(images.getByText(/This image has no description yet/)).toHaveCount(0);
  // The upload may still be scanned for a moment (409 media_not_ready): post again until accepted.
  const submit = page.getByRole('button', { name: 'Post', exact: true });
  await expect(async () => {
    if (await submit.isVisible()) await submit.click();
    await expect(page.getByText('Posted', { exact: true })).toBeVisible({ timeout: 3_000 });
  }).toPass({ timeout: 60_000, intervals: [2_000, 3_000, 5_000] });
  const ownCard = page.getByRole('article', { name: title });
  await expect(ownCard.getByRole('img', { name: alt })).toBeVisible();

  // The API returns the image with its alt text.
  const feed = await api<FeedPost[]>(peer, 'GET', `/communities/${community.id}/posts`);
  const posted = feed.find((post) => post.title === title);
  expect(posted?.image_count).toBe(1);
  expect(posted?.images).toHaveLength(1);
  expect(posted?.images[0]?.alt_text).toBe(alt);
  const fileId = posted?.images[0]?.file_id ?? '';
  const postId = posted?.id ?? '';

  // B sees the image in the feed: named by its alt text, shown from a data: URL.
  await peer.goto(`/communities/${community.id}`);
  await expect(pageHeading(peer, community.name)).toBeVisible();
  const card = peer.getByRole('article', { name: title });
  const image = card.getByRole('img', { name: alt });
  await expect(image).toBeVisible();
  await expect(image).toHaveAttribute('src', /^data:image\//);
  // …and full size, with the alt text as the caption.
  await card.getByRole('button', { name: 'View the image full size' }).click();
  const viewer = peer.getByRole('dialog', { name: 'Image' });
  await expect(viewer.getByRole('img', { name: alt })).toBeVisible();
  await expect(viewer.getByText(alt)).toBeVisible();
  await peer.keyboard.press('Escape');
  await expect(viewer).toHaveCount(0);
  await expect(card.getByRole('button', { name: 'View the image full size' })).toBeFocused();
  const readable = await apiResponse(peer, 'GET', `/files/${fileId}/access`);
  expect(readable.status(), await readable.text()).toBe(200);

  // B, moderating, removes the post: A (the author) no longer gets the image,
  // only the notice; B still sees it, labelled, to review it.
  await api(peer, 'POST', `/communities/${community.id}/moderation/actions`, {
    action: 'remove',
    target_type: 'post',
    target_id: postId,
    reason: 'Checking the receipt shows no card number',
  });
  await page.goto(`/posts/${postId}`);
  await expect(pageHeading(page, title)).toBeVisible();
  await expect(page.getByText('1 image removed by moderators')).toBeVisible();
  await expect(page.getByRole('img', { name: alt })).toHaveCount(0);
  await peer.goto(`/posts/${postId}`);
  await expect(peer.getByRole('img', { name: alt })).toBeVisible();
  await expect(
    peer.getByText('Removed by moderators: only moderators can see this image.'),
  ).toBeVisible();

  // Restored, A sees the image again; then A deletes the post (its images go with it).
  await api(peer, 'POST', `/communities/${community.id}/moderation/actions`, {
    action: 'restore',
    target_type: 'post',
    target_id: postId,
    reason: 'Nothing sensitive',
  });
  await page.goto(`/posts/${postId}`);
  await expect(pageHeading(page, title)).toBeVisible();
  await expect(page.getByRole('img', { name: alt })).toBeVisible();
  await page.getByRole('button', { name: 'Delete post' }).click();
  const confirm = page.getByRole('dialog', { name: 'Delete this post?' });
  await confirm.getByRole('button', { name: 'Delete post' }).click();
  await expect(page.getByText('Post deleted')).toBeVisible();

  // B no longer sees the post or its image, and the image can't be read any more.
  await peer.goto(`/communities/${community.id}`);
  await expect(pageHeading(peer, community.name)).toBeVisible();
  await expect(peer.getByRole('article', { name: title })).toHaveCount(0);
  await expect(peer.getByRole('img', { name: alt })).toHaveCount(0);
  const gone = await apiResponse(peer, 'GET', `/files/${fileId}/access`);
  expect(gone.status(), await gone.text()).toBeGreaterThanOrEqual(400);
});
