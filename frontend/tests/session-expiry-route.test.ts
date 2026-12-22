/**
 * Mid-page session expiry must redirect through the router guard's existing
 * revalidation path, preserving the current fullPath as the redirect target.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { createPinia, setActivePinia } from 'pinia';
import { useUserStore } from '@/stores/user';
import { useSystemStore } from '@/stores/system';
import router from '@/router';

const mockGetMe = vi.fn();

vi.mock('@/api/auth', () => ({
  login: vi.fn(),
  exchangeOIDCCode: vi.fn(),
  changePassword: vi.fn(),
  updatePreferences: vi.fn(),
  getMe: (...args: unknown[]) => mockGetMe(...args),
}));

beforeEach(() => {
  localStorage.clear();
  mockGetMe.mockReset();
  setActivePinia(createPinia());
});

describe('session-expiry route revalidation', () => {
  it('redirects to /login with the current fullPath as redirect', async () => {
    const systemStore = useSystemStore();
    systemStore.markInitialized();

    const userStore = useUserStore();
    userStore.setAuthenticatedSession('valid-token', {
      user_id: 'u1',
      username: 'alice',
      role: 'user',
      preferred_language: '',
    });

    await router.push('/library?q=x');
    await router.isReady();
    expect(router.currentRoute.value.fullPath).toBe('/library?q=x');

    userStore.expireSession('expired');

    await vi.waitFor(() => {
      expect(router.currentRoute.value.path).toBe('/login');
    });
    expect(router.currentRoute.value.query.redirect).toBe('/library?q=x');
    expect(userStore.sessionEndReason).toBe('expired');
  });
});
