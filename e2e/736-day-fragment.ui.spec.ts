import { expect } from '@playwright/test';
import { test, appUrl, e2eHeaders } from './navigation';
import { DavClient } from './utils';

test.use({
  extraHTTPHeaders: e2eHeaders({
    timelinePath: '/for-geo',
  }),
});

test.describe('@ui Timeline day fragment', () => {
  let id021: number;

  test.beforeAll(async ({ request }) => {
    const dav = new DavClient(request);
    // San Francisco, Jun 1 2019 (far below the top of the timeline).
    id021 = await dav.fileid('/for-geo/for-geo-021.jpg');
  });

  test('Direct load of #day/ scrolls to the date', async ({ page }) => {
    await page.goto(`${appUrl}/#day/2019-06-01`);
    await expect(page.locator(`.p-outer--${id021}`)).toBeInViewport({ timeout: 15000 });

    // The fragment is consumed after scrolling.
    await expect(page).not.toHaveURL(/#day\//);
  });
});
