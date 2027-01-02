/**
 * Regression test for getContinueWatching response-shape handling.
 *
 * The server returns a bare array inside the envelope
 * ({code, message, data: [...]}), while callers expect {items,total}.
 * Reading `.items` off the unwrapped array made the dashboard's
 * Continue Watching row (and the series in-progress lookup) permanently
 * empty. Both shapes must normalize to {items,total}.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';

const mockGet = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
  },
  apiRequest: {
    get: vi.fn(),
    post: vi.fn(),
  },
}));

import { getContinueWatching } from '@/api/library';

const item = { id: 'm1', title: 'Film', position: 30, duration: 600 };

beforeEach(() => {
  mockGet.mockReset();
});

describe('getContinueWatching', () => {
  it('unwraps the bare-array payload the server actually returns', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: [item] },
      status: 200,
      statusText: 'OK',
    });

    await expect(getContinueWatching()).resolves.toEqual({ items: [item], total: 1 });
  });

  it('accepts the paginated {items,total} shape defensively', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: { items: [item], total: 7 } },
      status: 200,
      statusText: 'OK',
    });

    await expect(getContinueWatching()).resolves.toEqual({ items: [item], total: 7 });
  });

  it('defaults total to the item count when the payload omits it', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: { items: [item] } },
      status: 200,
      statusText: 'OK',
    });

    await expect(getContinueWatching()).resolves.toEqual({ items: [item], total: 1 });
  });

  it('sends optional limit and show_id query params', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: [item] },
      status: 200,
      statusText: 'OK',
    });

    await getContinueWatching({ showId: 'show1', limit: 100 });

    expect(mockGet).toHaveBeenCalledWith('/library/continue', {
      query: { show_id: 'show1', limit: 100 },
      authFailureMode: 'soft',
    });
  });

  it('returns an empty list for empty or malformed payloads', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: [] },
      status: 200,
      statusText: 'OK',
    });
    await expect(getContinueWatching()).resolves.toEqual({ items: [], total: 0 });

    mockGet.mockResolvedValue({ data: null, status: 200, statusText: 'OK' });
    await expect(getContinueWatching()).resolves.toEqual({ items: [], total: 0 });

    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: { nope: true } },
      status: 200,
      statusText: 'OK',
    });
    await expect(getContinueWatching()).resolves.toEqual({ items: [], total: 0 });
  });
});
