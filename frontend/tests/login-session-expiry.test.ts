/**
 * Login page guidance after a session expires: the expired notice is shown,
 * the previous username is prefilled, and login returns to the redirect path.
 */
import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia, type Pinia } from 'pinia';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import { defineComponent, h } from 'vue';

const mockGet = vi.fn();
const mockPost = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
    post: (...args: unknown[]) => mockPost(...args),
    put: vi.fn(),
    delete: vi.fn(),
  },
  apiRequest: {
    get: (...args: unknown[]) => mockGet(...args),
    post: (...args: unknown[]) => mockPost(...args),
    put: vi.fn(),
    delete: vi.fn(),
  },
}));

import i18n from '@/plugins/i18n';
import LoginView from '@/views/LoginView.vue';
import { useUserStore } from '@/stores/user';

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

const HomeStub = defineComponent({
  name: 'HomeStub',
  setup() {
    return () => h('div', 'home');
  },
});

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/login', component: LoginView },
      { path: '/', component: HomeStub },
      { path: '/library', component: HomeStub },
    ],
  });
}

async function mountLogin(pinia: Pinia, router: Router) {
  const wrapper = mount(LoginView, {
    global: { plugins: [pinia, i18n, router] },
  });
  await flushPromises();
  return wrapper;
}

beforeEach(() => {
  localStorage.clear();
  mockGet.mockReset();
  mockPost.mockReset();
  mockGet.mockImplementation((url) => {
    if (url === '/system/status') {
      return Promise.resolve(
        envelope({
          initialized: true,
          allow_registration: false,
          guest_enabled: false,
          default_locale: 'en',
          supported_locales: ['en', 'zh', 'ja'],
        })
      );
    }
    if (url === '/auth/oidc/config') {
      return Promise.resolve(envelope({ enabled: false }));
    }
    if (url === '/auth/me') {
      return Promise.resolve(
        envelope({
          user_id: 'guest',
          username: 'guest',
          role: 'guest',
          preferred_language: '',
        })
      );
    }
    return Promise.reject(new Error('unexpected url ' + url));
  });
});

describe('LoginView session-expiry guidance', () => {
  it('shows the expired notice, prefills username, and redirects back after login', async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    const store = useUserStore(pinia);
    store.setAuthenticatedSession('old-token', {
      user_id: 'u1',
      username: 'alice',
      role: 'user',
      preferred_language: '',
    });
    store.expireSession('expired');

    const router = makeRouter();
    router.push('/login?redirect=%2Flibrary%3Fq%3Dx');
    await router.isReady();
    const wrapper = await mountLogin(pinia, router);

    expect(wrapper.text()).toContain('Your session has expired. Please sign in again.');
    const usernameInput = wrapper.find<HTMLInputElement>('#username');
    expect(usernameInput.element.value).toBe('alice');

    mockPost.mockResolvedValue(
      envelope({
        access_token: 'new-token',
        token_type: 'Bearer',
        expires_in: 3600,
        user: {
          user_id: 'u1',
          username: 'alice',
          role: 'user',
          preferred_language: '',
        },
      })
    );

    await wrapper.find<HTMLInputElement>('#password').setValue('secret');
    await wrapper.find('form').trigger('submit');
    await flushPromises();

    expect(mockPost.mock.calls[0]?.[0]).toBe('/auth/login');
    expect(mockPost.mock.calls[0]?.[1]).toEqual({ username: 'alice', password: 'secret' });
    expect(router.currentRoute.value.fullPath).toBe('/library?q=x');
    expect(store.status).toBe('authenticated');
    expect(store.sessionEndReason).toBe('');
  });

  it('does not show the expired notice on a fresh login page', async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    const router = makeRouter();
    router.push('/login');
    await router.isReady();
    const wrapper = await mountLogin(pinia, router);

    expect(wrapper.text()).not.toContain('Your session has expired.');
    expect(wrapper.find<HTMLInputElement>('#username').element.value).toBe('');
  });

  it('shows the guest-session-ended notice for a guest session', async () => {
    const pinia = createPinia();
    setActivePinia(pinia);
    const store = useUserStore(pinia);
    expect(await store.probeGuestSession()).toBe(true);
    store.expireSession('guest_unavailable');

    const router = makeRouter();
    router.push('/login');
    await router.isReady();
    const wrapper = await mountLogin(pinia, router);

    expect(wrapper.text()).toContain('Guest browsing is no longer available.');
  });
});
