import { describe, it, expect } from 'vitest';
import { mount } from '@vue/test-utils';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import MediaCard from '@/components/MediaCard.vue';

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

async function mountCard(item: Record<string, unknown>) {
  const router = makeRouter();
  router.push('/');
  await router.isReady();
  return mount(MediaCard, {
    props: { item },
    global: { plugins: [router] },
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
});
