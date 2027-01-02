import { describe, it, expect, beforeEach, vi } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import i18n from '@/plugins/i18n';
import MediaDetailView from '@/views/MediaDetailView.vue';

vi.mock('@/api/library', () => ({
  getMediaDetail: vi.fn(),
  getMediaProgressSilent: vi.fn(),
  getEpisodes: vi.fn(),
  getContinueWatching: vi.fn(),
  getExternalPlayers: vi.fn(),
  playExternalMedia: vi.fn(),
  setMediaStatus: vi.fn(),
}));

import {
  getContinueWatching,
  getEpisodes,
  getExternalPlayers,
  getMediaDetail,
  getMediaProgressSilent,
} from '@/api/library';

async function mountShow() {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/media/:id', component: MediaDetailView },
      { path: '/play/:id', component: { template: '<div />' } },
    ],
  });
  router.push('/media/show1');
  await router.isReady();
  const pinia = createPinia();
  setActivePinia(pinia);
  const wrapper = mount(MediaDetailView, { global: { plugins: [pinia, i18n, router] } });
  await flushPromises();
  return wrapper;
}

beforeEach(() => {
  setActivePinia(createPinia());
  vi.mocked(getMediaDetail).mockResolvedValue({
    id: 'show1',
    title: 'Series One',
    type: 'show',
  });
  vi.mocked(getMediaProgressSilent).mockResolvedValue(null);
  vi.mocked(getEpisodes).mockResolvedValue([
    { id: 's1e1', title: 'Episode 1', type: 'episode', season: 1, episode: 1, show_id: 'show1' },
    { id: 's1e2', title: 'Episode 2', type: 'episode', season: 1, episode: 2, show_id: 'show1' },
  ]);
  vi.mocked(getContinueWatching).mockImplementation(async (options) => {
    if (options?.showId === 'show1') {
      return { items: [{ id: 's1e2', title: 'Episode 2', type: 'episode', show_id: 'show1' }] };
    }
    return { items: [] };
  });
  vi.mocked(getExternalPlayers).mockResolvedValue([]);
  window.scrollTo = () => {};
});

describe('MediaDetailView series continue watching', () => {
  it('resumes the in-progress episode from the show-scoped continue list', async () => {
    const wrapper = await mountShow();

    expect(getContinueWatching).toHaveBeenCalledWith({ showId: 'show1', limit: 100 });
    const play = wrapper.get('a.play-btn');
    expect(play.attributes('href')).toBe('/play/s1e2');
    expect(play.text()).toContain('Resume');

    wrapper.unmount();
  });
});
