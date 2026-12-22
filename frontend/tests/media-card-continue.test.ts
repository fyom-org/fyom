import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import MediaCard from '@/components/MediaCard.vue';
import i18n from '@/plugins/i18n';

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/', component: { template: '<div />' } },
      { path: '/media/:id', component: { template: '<div />' } },
      { path: '/play/:id', component: { template: '<div />' } },
    ],
  });
}

async function mountCard(item: Record<string, unknown>, landscape = false) {
  const router = makeRouter();
  router.push('/');
  await router.isReady();
  return mount(MediaCard, {
    props: { item, landscape },
    global: { plugins: [router, i18n] },
  });
}

describe('MediaCard continue-watching episode context', () => {
  it('uses show_title as the heading and shows the episode code and title', async () => {
    const wrapper = await mountCard({
      id: 'ep1',
      type: 'episode',
      title: 'The Second Episode',
      show_title: 'A Show',
      season: 1,
      episode: 2,
      position: 60,
      duration: 1200,
    });

    expect(wrapper.find('.title').text()).toBe('A Show');
    expect(wrapper.find('.episode-label').text()).toBe('S01 E02 · The Second Episode');
  });

  it('keeps the episode title when show_title is unavailable', async () => {
    const wrapper = await mountCard({
      id: 'ep1',
      type: 'episode',
      title: 'The Second Episode',
      season: 1,
      episode: 2,
      position: 60,
      duration: 1200,
    });

    expect(wrapper.find('.title').text()).toBe('The Second Episode');
    expect(wrapper.find('.episode-label').exists()).toBe(false);
    expect(wrapper.find('.type-badge').text()).toBe('episode');
  });

  it('uses a 16:9 backdrop for landscape cards', async () => {
    const wrapper = await mountCard(
      {
        id: 'ep1',
        type: 'episode',
        title: 'The Second Episode',
        show_title: 'A Show',
        backdrop_url: '/backdrop/ep1',
        poster_url: '/poster/ep1',
        season: 1,
        episode: 2,
        position: 60,
        duration: 1200,
      },
      true
    );

    expect(wrapper.find('.poster-wrap').classes()).toContain('landscape');
    expect(wrapper.find('.poster-wrap img').attributes('src')).toBe('/backdrop/ep1');
  });

  it('falls back to the poster when a landscape movie has no backdrop', async () => {
    const wrapper = await mountCard(
      {
        id: 'm1',
        type: 'movie',
        title: 'A Movie',
        poster_url: '/poster/m1',
        position: 60,
        duration: 1200,
      },
      true
    );

    expect(wrapper.find('.poster-wrap img').attributes('src')).toBe('/poster/m1');
  });

  it('does not use a backdrop on regular poster cards', async () => {
    const wrapper = await mountCard({
      id: 'm1',
      type: 'movie',
      title: 'A Movie',
      backdrop_url: '/backdrop/m1',
      poster_url: '/poster/m1',
    });

    expect(wrapper.find('.poster-wrap').classes()).not.toContain('landscape');
    expect(wrapper.find('.poster-wrap img').attributes('src')).toBe('/poster/m1');
  });

  it('leaves non-episode rows unchanged', async () => {
    const wrapper = await mountCard({
      id: 'm1',
      type: 'movie',
      title: 'A Movie',
      year: 2024,
      show_title: 'Ignored for movies',
      position: 60,
      duration: 1200,
    });

    expect(wrapper.find('.title').text()).toBe('A Movie');
    expect(wrapper.find('.episode-label').exists()).toBe(false);
    expect(wrapper.find('.year').text()).toBe('2024');
  });

  it('renders a localized status badge', async () => {
    const wrapper = await mountCard({
      id: 'm1',
      type: 'movie',
      title: 'A Movie',
      user_status: 'watching',
    });

    expect(wrapper.find('.status-badge').text()).toBe('Watching');
    expect(wrapper.find('.status-badge').classes()).toContain('status-watching');
  });

  it('omits the status badge for unset status', async () => {
    const wrapper = await mountCard({
      id: 'm1',
      type: 'movie',
      title: 'A Movie',
      user_status: 'none',
    });

    expect(wrapper.find('.status-badge').exists()).toBe(false);
  });
});
