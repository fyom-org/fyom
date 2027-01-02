import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import i18n from '@/plugins/i18n';
import ProfileView from '@/views/ProfileView.vue';
import MediaDetailView from '@/views/MediaDetailView.vue';
import { useUserStore } from '@/stores/user';
import { SHOW_CAST_KEY } from '@/composables/useShowCast';

vi.mock('@/api/library', () => ({
  getMediaDetail: vi.fn(),
  getMediaProgressSilent: vi.fn(),
  getEpisodes: vi.fn(),
  getContinueWatching: vi.fn(),
  getExternalPlayers: vi.fn(),
  playExternalMedia: vi.fn(),
  setMediaStatus: vi.fn(),
}));

import { getContinueWatching, getEpisodes, getExternalPlayers, getMediaDetail, getMediaProgressSilent } from '@/api/library';

async function mountProfile() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/profile', component: ProfileView },
      { path: '/admin', component: { template: '<div />' } },
      { path: '/login', component: { template: '<div />' } },
    ],
  });
  router.push('/profile');
  await router.isReady();
  const pinia = createPinia();
  setActivePinia(pinia);
  const userStore = useUserStore();
  userStore.user = {
    user_id: 'u1',
    username: 'alice',
    role: 'user',
    preferred_language: 'en',
  };
  const wrapper = mount(ProfileView, { global: { plugins: [pinia, i18n, router] } });
  await flushPromises();
  return wrapper;
}

async function mountDetail() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/media/:id', component: MediaDetailView }],
  });
  router.push('/media/m1');
  await router.isReady();
  const pinia = createPinia();
  setActivePinia(pinia);
  const wrapper = mount(MediaDetailView, { global: { plugins: [pinia, i18n, router] } });
  await flushPromises();
  return wrapper;
}

beforeEach(() => {
  setActivePinia(createPinia());
  window.localStorage.removeItem(SHOW_CAST_KEY);
  vi.mocked(getMediaDetail).mockResolvedValue({
    id: 'm1',
    title: 'Film One',
    type: 'movie',
    actors: [{ name: 'Ada Lovelace', role: 'Lead' }],
  });
  vi.mocked(getMediaProgressSilent).mockResolvedValue(null);
  vi.mocked(getEpisodes).mockResolvedValue([]);
  vi.mocked(getContinueWatching).mockResolvedValue({ items: [] });
  vi.mocked(getExternalPlayers).mockResolvedValue([]);
  window.scrollTo = () => {};
});

describe('ProfileView show cast', () => {
  it('shows cast by default and persists hiding it', async () => {
    const wrapper = await mountProfile();
    const toggle = wrapper.get('input[type="checkbox"][data-pref="show-cast"]');
    expect((toggle.element as HTMLInputElement).checked).toBe(true);

    await toggle.setValue(false);
    expect(window.localStorage.getItem(SHOW_CAST_KEY)).toBe('false');
    wrapper.unmount();

    const restored = await mountProfile();
    expect(
      (restored.get('input[type="checkbox"][data-pref="show-cast"]').element as HTMLInputElement)
        .checked,
    ).toBe(false);
    restored.unmount();
  });
});

describe('MediaDetailView show cast', () => {
  it('renders the cast list by default', async () => {
    const wrapper = await mountDetail();
    expect(wrapper.find('.cast-section').exists()).toBe(true);
    expect(wrapper.text()).toContain('Ada Lovelace');
    wrapper.unmount();
  });

  it('hides the cast list when the preference is off', async () => {
    window.localStorage.setItem(SHOW_CAST_KEY, 'false');
    const wrapper = await mountDetail();
    expect(wrapper.find('.cast-section').exists()).toBe(false);
    expect(wrapper.text()).not.toContain('Ada Lovelace');
    wrapper.unmount();
  });
});
