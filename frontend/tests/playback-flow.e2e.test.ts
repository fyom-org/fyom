import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { test, expect } from './e2e/fixtures';
import type { APIRequestContext, APIResponse, Page } from '@playwright/test';
// Production-mode full-flow smoke: register/login, browse the library,
// open a movie detail (incl. guest stars), open a show and its episode,
// and open admin settings. Fixtures under tests/fixtures/media are
// imported through the real API in beforeAll, so the spec exercises the
// same paths a user hits. Seeded libraries are deleted in afterAll.

const USERNAME = 'e2eadmin';
const PASSWORD = 'E2ePassword123!';
const here = path.dirname(fileURLToPath(import.meta.url));
const MEDIA_ROOT = path.join(here, 'fixtures', 'media');
const MOVIES_DIR = path.join(MEDIA_ROOT, 'movies');
const SHOWS_DIR = path.join(MEDIA_ROOT, 'shows');
const STAMP = Date.now();

let adminToken = '';
let movieLibraryId = '';
let showLibraryId = '';

async function dataOf(res: APIResponse): Promise<Record<string, unknown>> {
  const text = await res.text();
  expect(res.ok(), `request failed: ${res.status()} ${text}`).toBeTruthy();
  const body = JSON.parse(text) as { data?: Record<string, unknown> };
  return body.data ?? {};
}

function authHeaders(): Record<string, string> {
  return { Authorization: `Bearer ${adminToken}` };
}

async function ensureAdminToken(request: APIRequestContext): Promise<string> {
  // Register does not return a token (user payload only) and fails
  // when the user already exists; always finish with a login.
  await request.post('/api/v1/auth/register', {
    data: { username: USERNAME, password: PASSWORD },
  });
  const login = await request.post('/api/v1/auth/login', {
    data: { username: USERNAME, password: PASSWORD },
  });
  const data = await dataOf(login);
  return String(data.token ?? data.access_token ?? '');
}

async function createLibrary(
  request: APIRequestContext,
  name: string,
  type: string,
  sourcePath: string,
): Promise<string> {
  const res = await request.post('/api/v1/admin/libraries', {
    headers: authHeaders(),
    data: {
      name,
      type,
      provider_id: 'local',
      source_path: sourcePath,
      metadata_source: 'nfo',
    },
  });
  const data = await dataOf(res);
  return String(data.id ?? '');
}

async function importAndWait(
  request: APIRequestContext,
  libraryId: string,
  sourcePath: string,
): Promise<void> {
  const res = await request.post('/api/v1/library/import', {
    headers: authHeaders(),
    data: { source_path: sourcePath, provider_id: 'local', library_id: libraryId },
  });
  const data = await dataOf(res);
  const jobId = String(data.job_id ?? '');
  expect(jobId, 'import did not return a job id').not.toBe('');

  const done = new Set(['done', 'completed', 'success']);
  const deadline = Date.now() + 60_000;
  for (;;) {
    const jobRes = await request.get(`/api/v1/library/jobs/${jobId}`, {
      headers: authHeaders(),
    });
    const job = await dataOf(jobRes);
    const status = String(job.status ?? '');
    if (done.has(status)) return;
    if (status === 'failed' || status === 'cancelled' || status === 'error') {
      throw new Error(`import job ${jobId} ended with status ${status}: ${String(job.error_msg ?? '')}`);
    }
    if (Date.now() >= deadline) {
      throw new Error(`import job ${jobId} still ${status} after 60s`);
    }
        // Polling a real async import job on the server clock; fake timers cannot drive server-side completion, so a real interval is required.
    const { promise, resolve } = Promise.withResolvers<void>();
    setTimeout(resolve, 500);
    await promise;
  }
}

async function loginViaUi(page: Page): Promise<void> {
  await page.goto('/login');
  await page.fill('#username', USERNAME);
  await page.fill('#password', PASSWORD);
  await page.click('button[type="submit"]');
  await expect(page).not.toHaveURL(/\/login/, { timeout: 15_000 });
}

test.beforeAll(async ({ request }) => {
  adminToken = await ensureAdminToken(request);
  expect(adminToken, 'admin token acquired').not.toBe('');
  movieLibraryId = await createLibrary(
    request,
    `e2e-smoke-movies-${STAMP}`,
    'movie',
    MOVIES_DIR,
  );
  showLibraryId = await createLibrary(
    request,
    `e2e-smoke-shows-${STAMP}`,
    'show',
    SHOWS_DIR,
  );
  await importAndWait(request, movieLibraryId, MOVIES_DIR);
  await importAndWait(request, showLibraryId, SHOWS_DIR);
});

test.afterAll(async ({ request }) => {
  for (const id of [movieLibraryId, showLibraryId]) {
    if (!id) continue;
    // Best-effort cleanup: remove items with the library, then the library.
    await request
      .delete(`/api/v1/admin/libraries/${id}/items`, { headers: authHeaders() })
      .catch(() => undefined);
    await request
      .delete(`/api/v1/admin/libraries/${id}`, { headers: authHeaders() })
      .catch(() => undefined);
  }
});

test('prod smoke: login, library, movie detail, episode detail, settings', async ({
  freshPage: page,
}) => {
  await loginViaUi(page);

  await page.goto('/library');
  await expect(page.getByText('Example Film').first()).toBeVisible();

  await page.getByText('Example Film').first().click();
  await expect(page).toHaveURL(/\/media\//);
  await expect(page.getByText('An overview of the example film.')).toBeVisible();
  await expect(page.getByText('Grace Guest')).toBeVisible();

  await page.goto('/library');
  await page.getByText('Example Show').first().click();
  await expect(page.getByText('Pilot Episode').first()).toBeVisible();
  await page.getByText('Pilot Episode').first().click();
  await expect(page.getByText('The pilot episode plot.').first()).toBeVisible();

  await page.goto('/admin/settings');
  await expect(page.getByText(/settings/i).first()).toBeVisible();
});

test('lazy route chunks and CSS load in a fresh context', async ({ freshPage: page }) => {
  await loginViaUi(page);
  const failed: string[] = [];
  const cssOk: string[] = [];
  const jsOk = new Set<string>();
  page.on('response', (res) => {
    const url = res.url();
    if (url.endsWith('.css')) {
      if (res.status() >= 400) failed.push(url);
      else cssOk.push(url);
    }
    if (url.endsWith('.js')) {
      if (res.status() >= 400) failed.push(url);
      else jsOk.add(url);
    }
  });

  await page.goto('/library');
  await expect(page.getByText('Example Film').first()).toBeVisible();

  await page.goto('/admin/media');
  await expect(page.locator('.admin-page').first()).toBeVisible();

  await page.goto('/admin/providers');
  await expect(page.locator('.admin-page').first()).toBeVisible();

  expect(failed).toEqual([]);
  expect(cssOk.length).toBeGreaterThan(0);
  // Entry chunk plus at least one lazy route chunk, loaded fresh
  // (a new browser context has no cache or storage, like incognito).
  expect(jsOk.size).toBeGreaterThan(1);
  const sheetCount = await page.evaluate(() => document.styleSheets.length);
  expect(sheetCount).toBeGreaterThan(0);
});
