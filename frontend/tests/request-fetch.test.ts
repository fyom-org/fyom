import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { apiRequest, authRequest } from '@/api/request';
import { getErrorCode, getHttpStatus, getSafeApiErrorMessage } from '@/lib/api/errors';

function jsonResponse(status: number, body: unknown, statusText = 'OK') {
  return new Response(JSON.stringify(body), {
    status,
    statusText,
    headers: { 'content-type': 'application/json' },
  });
}

beforeEach(() => {
  localStorage.clear();
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

describe('native fetch request layer', () => {
  it('sends query params, locale, and the bearer token', async () => {
    localStorage.setItem('token', 'session-token');
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, { ok: true }));
    vi.stubGlobal('fetch', fetchMock);

    const response = await authRequest.get<{ ok: boolean }>('/library', {
      query: { page: 2, q: 'film' },
    });

    expect(response.data).toEqual({ ok: true });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/api/v1/library?page=2&q=film');
    expect(init.method).toBe('GET');
    const headers = init.headers as Record<string, string>;
    expect(headers.Authorization).toBe('Bearer session-token');
    expect(headers['Accept-Language']).toBeTruthy();
  });

  it('serializes JSON bodies for POST requests', async () => {
    const fetchMock = vi.fn().mockResolvedValue(jsonResponse(200, { id: 'lib-1' }));
    vi.stubGlobal('fetch', fetchMock);

    await apiRequest.post('/admin/libraries', { name: 'Movies' });

    const [, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(init.method).toBe('POST');
    expect(init.body).toBe(JSON.stringify({ name: 'Movies' }));
    const headers = init.headers as Record<string, string>;
    expect(headers['Content-Type']).toBe('application/json');
    expect(headers.Accept).toBe('application/json');
    expect(headers.Authorization).toBeUndefined();
  });

  it('keeps text subtitle responses as strings', async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response('1\n00:00:01,000 --> 00:00:02,000\nHello\n', {
        status: 200,
        headers: { 'content-type': 'text/plain; charset=utf-8' },
      })
    );
    vi.stubGlobal('fetch', fetchMock);

    const response = await authRequest.get<string>('/media/m1/subtitles/0');
    expect(response.data).toContain('Hello');
  });

  it('throws an API error with status and parsed body', async () => {
    const fetchMock = vi
      .fn()
      .mockImplementation(() =>
        Promise.resolve(
          jsonResponse(404, { error_code: 'not_found', message: 'missing' }, 'Not Found')
        )
      );
    vi.stubGlobal('fetch', fetchMock);

    await expect(authRequest.get('/library/missing')).rejects.toMatchObject({
      status: 404,
      response: {
        status: 404,
        data: { error_code: 'not_found', message: 'missing' },
      },
    });

    try {
      await authRequest.get('/library/missing');
    } catch (error) {
      expect(getHttpStatus(error)).toBe(404);
      expect(getErrorCode(error)).toBe('not_found');
      expect(getSafeApiErrorMessage(error, 'errors.generic')).toBe(
        'The requested resource was not found.'
      );
    }
  });
});
