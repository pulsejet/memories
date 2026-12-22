import { expect } from '@playwright/test';
import { randomBytes } from 'crypto';
import { test, appUrl, e2eHeaders } from './navigation';
import { DavClient } from './utils';

test.use({
  extraHTTPHeaders: e2eHeaders({
    timelinePath: '/for-edit-exif',
  }),
});

test.describe('@api Image setExif', () => {
  let fileid: number;

  test.beforeAll(async ({ request }) => {
    const dav = new DavClient(request);
    fileid = await dav.fileid('/for-edit-exif/api_set_exif.jpg');
  });

  test('Set and verify description via setExif', async ({ request }) => {
    const dav = new DavClient(request);
    // Generate random hex strings for description and title
    const randomDesc = randomBytes(16).toString('hex');
    const randomTitle = randomBytes(16).toString('hex');

    // Set description and title using setExif
    const setRes = await request.patch(`${appUrl}/api/image/set-exif/${fileid}`, {
      data: {
        id: fileid,
        raw: {
          Description: randomDesc,
          Title: randomTitle,
        },
      },
    });
    expect(setRes.ok()).toBeTruthy();

    // Get info and verify description and title match
    const after = await dav.imageInfo(fileid);
    expect(after.exif?.Description).toBe(randomDesc);
    expect(after.exif?.Title).toBe(randomTitle);
  });

  test('Set and clear rating via setExif', async ({ request }) => {
    const dav = new DavClient(request);

    for (const Rating of [4, 0]) {
      const res = await request.patch(`${appUrl}/api/image/set-exif/${fileid}`, {
        data: { raw: { Rating } },
      });
      expect(res.ok()).toBeTruthy();
      expect((await dav.imageInfo(fileid)).exif?.Rating).toBe(Rating);
    }
  });
});
