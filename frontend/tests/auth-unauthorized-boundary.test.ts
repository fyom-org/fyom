/**
 * Session-expiry boundary tests.
 *
 * Exercises the real request layer and user store:
 * - 401 on foreground requests signals session expiry and ends the session
 * - silent/background 401s and 403s leave the session untouched
 * - invalid_credentials 401s (change-password wrong old password) do not log out
 * - startup rehydration 401 and explicit verifySession() 401 record the reason
 * - the transition is idempotent for concurrent 401 signals
 */

import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { setActivePinia, createPinia } from 'pinia';
import { useUserStore } from '@/stores/user';
import { authRequest } from '@/api/request';
import type { User } from '@/api/types';

interface SessionStore {
  setAuthenticatedSession(token: string, user: User): void;
}

const mockGetMe = vi.fn();

vi.mock('@/api/auth', () => ({
  login: vi.fn(),
  exchangeOIDCCode: vi.fn(),
  changePassword: vi.fn(),
  updatePreferences: vi.fn(),
  getMe: (...args: unknown[]) => mockGetMe(...args),
}));

function authenticate(store: SessionStore) {
  localStorage.setItem('token', 'valid-token');
  store.setAuthenticatedSession('valid-token', {
    user_id: 'user-1',
    username: 'alice',
    role: 'user',
    preferred_language: '',
  });
}

function fakeFetchResponse(status: number, body: Record<string, unknown>) {
  return new Response(JSON.stringify({ code: status, message: 'error', ...body }), {
    status,
    headers: { 'content-type': 'application/json' },
  });
}

function dispatchSessionExpired(detail: Record<string, unknown>) {
  window.dispatchEvent(new CustomEvent('auth:session-expired', { detail }));
}

beforeEach(() => {
  setActivePinia(createPinia());
  localStorage.clear();
  mockGetMe.mockReset();
});

afterEach(() => {
  localStorage.clear();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('store: session-expired event', () => {
  it('clears an authenticated session, remembers username, and sets reason', () => {
    const store = useUserStore();
    authenticate(store);

    dispatchSessionExpired({ status: 401, errorCode: 'unauthorized' });

    expect(store.status).toBe('anonymous');
    expect(store.token).toBeNull();
    expect(store.user).toBeNull();
    expect(localStorage.getItem('token')).toBeNull();
    expect(store.sessionEndReason).toBe('expired');
    expect(store.lastUsername).toBe('alice');
    expect(localStorage.getItem('last_username')).toBe('alice');
  });

  it('ignores invalid_credentials 401s (change-password wrong old password)', () => {
    const store = useUserStore();
    authenticate(store);

    dispatchSessionExpired({ status: 401, errorCode: 'invalid_credentials' });

    expect(store.status).toBe('authenticated');
    expect(store.token).toBe('valid-token');
    expect(localStorage.getItem('token')).toBe('valid-token');
    expect(store.sessionEndReason).toBe('');
  });

  it('ignores 403 and non-401 signals', () => {
    const store = useUserStore();
    authenticate(store);

    dispatchSessionExpired({ status: 403, errorCode: 'forbidden' });
    dispatchSessionExpired({ status: 500, errorCode: 'internal_error' });

    expect(store.status).toBe('authenticated');
    expect(store.sessionEndReason).toBe('');
  });

  it('ignores 401 signals while anonymous', () => {
    const store = useUserStore();
    store.setAnonymous();

    dispatchSessionExpired({ status: 401, errorCode: 'unauthorized' });

    expect(store.status).toBe('anonymous');
    expect(store.sessionEndReason).toBe('');
  });

  it('ends a guest session with guest_unavailable and does not prefill guest', async () => {
    mockGetMe.mockResolvedValue({
      user_id: 'guest',
      username: 'guest',
      role: 'guest',
      preferred_language: '',
    });
    const store = useUserStore();
    expect(await store.probeGuestSession()).toBe(true);

    dispatchSessionExpired({ status: 401, errorCode: 'unauthorized' });

    expect(store.status).toBe('anonymous');
    expect(store.sessionEndReason).toBe('guest_unavailable');
    expect(store.lastUsername).toBe('');
  });

  it('is idempotent across repeated 401 signals', () => {
    const store = useUserStore();
    authenticate(store);

    dispatchSessionExpired({ status: 401, errorCode: 'unauthorized' });
    dispatchSessionExpired({ status: 401, errorCode: 'unauthorized' });

    expect(store.status).toBe('anonymous');
    expect(store.sessionEndReason).toBe('expired');
    expect(localStorage.getItem('token')).toBeNull();
  });
});

describe('request layer -> store integration', () => {
  it('foreground 401 dispatches auth:session-expired and ends the session', async () => {
    const store = useUserStore();
    authenticate(store);
    const events: unknown[] = [];
    const listener = (event: Event) => {
      if ('detail' in event) {
        events.push(event.detail);
      }
    };
    window.addEventListener('auth:session-expired', listener);
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        fakeFetchResponse(401, { error_code: 'unauthorized' })
      )
    );

    await expect(authRequest.get('/library')).rejects.toBeTruthy();

    window.removeEventListener('auth:session-expired', listener);
    expect(events).toEqual([
      {
        status: 401,
        mode: 'soft',
        errorCode: 'unauthorized',
        method: 'GET',
        url: '/library',
      },
    ]);
    expect(store.status).toBe('anonymous');
    expect(store.sessionEndReason).toBe('expired');
    expect(localStorage.getItem('token')).toBeNull();
  });

  it('invalid_credentials 401 does not end the session', async () => {
    const store = useUserStore();
    authenticate(store);
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        fakeFetchResponse(401, { error_code: 'invalid_credentials' })
      )
    );

    await expect(authRequest.put('/auth/me/password', {})).rejects.toBeTruthy();

    expect(store.status).toBe('authenticated');
    expect(store.sessionEndReason).toBe('');
  });

  it('silent background 401 does not end the session', async () => {
    const store = useUserStore();
    authenticate(store);
    const listener = vi.fn();
    window.addEventListener('auth:session-expired', listener);
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        fakeFetchResponse(401, { error_code: 'unauthorized' })
      )
    );

    await expect(
      authRequest.put('/media/1/progress', {}, { authFailureMode: 'silent' })
    ).rejects.toBeTruthy();

    window.removeEventListener('auth:session-expired', listener);
    expect(listener).not.toHaveBeenCalled();
    expect(store.status).toBe('authenticated');
    expect(store.token).toBe('valid-token');
  });

  it('403 does not end the session', async () => {
    const store = useUserStore();
    authenticate(store);
    const listener = vi.fn();
    window.addEventListener('auth:session-expired', listener);
    vi.stubGlobal(
      'fetch',
      vi.fn().mockResolvedValue(
        fakeFetchResponse(403, { error_code: 'forbidden' })
      )
    );

    await expect(authRequest.get('/admin/libraries')).rejects.toBeTruthy();

    window.removeEventListener('auth:session-expired', listener);
    expect(listener).not.toHaveBeenCalled();
    expect(store.status).toBe('authenticated');
  });
});

describe('startup and verification 401', () => {
  it('rehydrateSession 401 clears the token and records expired reason', async () => {
    localStorage.setItem('token', 'stale-token');
    mockGetMe.mockRejectedValue({
      response: { status: 401, data: { error_code: 'unauthorized' } },
    });
    const store = useUserStore();

    await store.rehydrateSession();

    expect(store.status).toBe('anonymous');
    expect(localStorage.getItem('token')).toBeNull();
    expect(store.sessionEndReason).toBe('expired');
  });

  it('verifySession re-checks /auth/me when currently authenticated', async () => {
    const store = useUserStore();
    authenticate(store);
    mockGetMe.mockRejectedValue({
      response: { status: 401, data: { error_code: 'unauthorized' } },
    });

    const verified = await store.verifySession();

    expect(mockGetMe).toHaveBeenCalledTimes(1);
    expect(verified).toBe(false);
    expect(store.status).toBe('anonymous');
    expect(store.sessionEndReason).toBe('expired');
  });
});
