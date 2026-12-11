/**
 * Regression test for getMediaGenres envelope handling.
 *
 * authRequest resolves with HttpClientResponse whose `data` is the raw
 * API envelope ({code, message, data: payload}). Reading `genres` off
 * that outer object (instead of unwrapping one level) made the genre
 * facet list permanently empty in the browser.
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

import { getMediaGenres } from '@/api/library';

beforeEach(() => {
  mockGet.mockReset();
});

describe('getMediaGenres', () => {
  it('unwraps the envelope and returns the genres payload', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: { genres: ['Action', 'Drama'] } },
      status: 200,
      statusText: 'OK',
    });

    await expect(getMediaGenres({ type: 'movie' })).resolves.toEqual(['Action', 'Drama']);
    expect(mockGet).toHaveBeenCalledWith(
      '/library/genres',
      expect.objectContaining({ authFailureMode: 'soft' }),
    );
  });

  it('returns an empty list when the payload has no genres', async () => {
    mockGet.mockResolvedValue({
      data: { code: 0, message: 'ok', data: {} },
      status: 200,
      statusText: 'OK',
    });

    await expect(getMediaGenres()).resolves.toEqual([]);
  });

  it('returns an empty list when the response body is not an object', async () => {
    mockGet.mockResolvedValue({ data: null, status: 200, statusText: 'OK' });

    await expect(getMediaGenres()).resolves.toEqual([]);
  });
});
