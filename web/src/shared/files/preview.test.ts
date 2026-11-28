import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { API, envelope } from '@/tests/fixtures';
import { server } from '@/tests/msw/server';
import { fileAccess, loadFilePreview } from './preview';

const FILE_ID = '5b1f8a52-7d2e-4c2a-9f4a-1d1e2f3a4b5c';
const PNG = new Uint8Array([137, 80, 78, 71, 13, 10, 26, 10]);

function access(variant: 'original' | 'thumb' | 'preview', note?: string) {
  const path = variant === 'original' ? 'content' : `variants/${variant}`;
  return envelope({
    url: `http://localhost:8080/api/v1/files/${FILE_ID}/${path}?exp=1&sub=u&sig=s`,
    expires_at: '2026-11-16T08:05:00Z',
    content_type: 'image/png',
    filename: variant === 'original' ? 'lunch.png' : `lunch-${variant}.png`,
    variant,
    ...(variant === 'original' ? {} : { width: 256, height: 171 }),
    ...(note ? { note } : {}),
  });
}

describe('file previews', () => {
  it('asks for the variant and downloads what the link serves', async () => {
    const asked: (string | null)[] = [];
    server.use(
      http.get(`${API}/files/:fileId/access`, ({ request }) => {
        const variant = new URL(request.url).searchParams.get('variant');
        asked.push(variant);
        return HttpResponse.json(access(variant === 'thumb' ? 'thumb' : 'original'));
      }),
      http.get(`http://localhost:8080/api/v1/files/:fileId/variants/thumb`, () =>
        HttpResponse.arrayBuffer(PNG.buffer, { headers: { 'Content-Type': 'image/png' } }),
      ),
    );
    const link = await fileAccess(FILE_ID, undefined, 'thumb');
    expect(link.variant).toBe('thumb');
    expect(link.width).toBe(256);
    const preview = await loadFilePreview(FILE_ID, undefined, 'thumb');
    expect(preview.variant).toBe('thumb');
    expect(preview.contentType).toBe('image/png');
    expect(preview.src).toMatch(/^data:image\/png;base64,/u);
    expect(asked).toEqual(['thumb', 'thumb']);
  });

  it('falls back to the original the server serves while the variant is pending', async () => {
    let askedVariant: string | null = null;
    server.use(
      http.get(`${API}/files/:fileId/access`, ({ request }) => {
        askedVariant = new URL(request.url).searchParams.get('variant');
        return HttpResponse.json(access('original', 'variant_pending'));
      }),
      http.get(`http://localhost:8080/api/v1/files/:fileId/content`, () =>
        HttpResponse.arrayBuffer(PNG.buffer, { headers: { 'Content-Type': 'image/png' } }),
      ),
    );
    const preview = await loadFilePreview(FILE_ID, undefined, 'preview');
    expect(askedVariant).toBe('preview');
    expect(preview.variant).toBe('original');
    expect(preview.src).toMatch(/^data:image\/png;base64,/u);
  });

  it('sends no variant by default and gives non-images no data URL', async () => {
    let query = '';
    server.use(
      http.get(`${API}/files/:fileId/access`, ({ request }) => {
        query = new URL(request.url).search;
        return HttpResponse.json(
          envelope({
            url: `http://localhost:8080/api/v1/files/${FILE_ID}/content?exp=1&sub=u&sig=s`,
            expires_at: '2026-11-16T08:05:00Z',
            content_type: 'application/pdf',
            filename: 'bill.pdf',
            variant: 'original',
            note: 'variant_unavailable',
          }),
        );
      }),
    );
    const preview = await loadFilePreview(FILE_ID);
    expect(query).toBe('');
    expect(preview).toEqual({ contentType: 'application/pdf', src: null, variant: 'original' });
  });
});
