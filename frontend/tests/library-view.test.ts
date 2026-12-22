import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';

const mockGet = vi.fn();
const mockApiRequest = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
  },
  apiRequest: (...args: unknown[]) => mockApiRequest(...args),
}));

import i18n from '@/plugins/i18n';
import LibraryView from '@/views/LibraryView.vue';

const movie = {
  id: 'm1',
  type: 'movie',
  title: 'A Movie',
  year: 2024,
  user_status: 'watching',
};

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [
      { path: '/library', component: LibraryView },
      { path: '/library/:libraryId', component: LibraryView },
      { path: '/media/:id', component: { template: '<div />' } },
    ],
  });
}

async function mountView() {
  const router = makeRouter();
  router.push('/library');
  await router.isReady();
  const wrapper = mount(LibraryView, { global: { plugins: [createPinia(), i18n, router] } });
  await flushPromises();
  await flushPromises();
  return wrapper;
}

beforeEach(() => {
  setActivePinia(createPinia());
  mockGet.mockReset();
  mockApiRequest.mockReset();
  mockApiRequest.mockResolvedValue(envelope([{ id: 'lib-1', name: 'Movies', type: 'movie' }]));
  mockGet.mockImplementation((url: string) => {
    if (url === '/library/genres') {
      return Promise.resolve(envelope({ genres: ['Drama'] }));
    }
    if (url === '/library') {
      return Promise.resolve(
        envelope({ items: [movie], total: 1, page: 1, page_size: 20, total_pages: 1 })
      );
    }
    return Promise.reject(new Error(`unexpected GET ${url}`));
  });
});

describe('LibraryView presentation', () => {
  it('shows a skeleton until the first page arrives', async () => {
    let resolveList: ((value: unknown) => void) | undefined;
    mockGet.mockImplementation((url: string) => {
      if (url === '/library/genres') return Promise.resolve(envelope({ genres: [] }));
      if (url === '/library') {
        return new Promise((resolve) => {
          resolveList = resolve;
        });
      }
      return Promise.reject(new Error(`unexpected GET ${url}`));
    });

    const router = makeRouter();
    router.push('/library');
    await router.isReady();
    const wrapper = mount(LibraryView, { global: { plugins: [createPinia(), i18n, router] } });
    await flushPromises();

    expect(wrapper.find('.skeleton-grid').exists()).toBe(true);
    expect(wrapper.find('.loading-state').exists()).toBe(false);

    resolveList?.(envelope({ items: [], total: 0, page: 1, page_size: 20, total_pages: 0 }));
    await flushPromises();
    await flushPromises();
    expect(wrapper.find('.skeleton-grid').exists()).toBe(false);
    wrapper.unmount();
  });

  it('renders a localized status badge and card title', async () => {
    const wrapper = await mountView();
    expect(wrapper.find('.media-card .title').text()).toBe('A Movie');
    expect(wrapper.find('.media-card .status-badge').text()).toBe('Watching');
    wrapper.unmount();
  });

  it('renders localized sort options', async () => {
    const wrapper = await mountView();
    const text = wrapper.find('.sort-select').text();
    expect(text).toContain('Title Z-A');
    expect(text).toContain('Oldest First');
    wrapper.unmount();
  });
});
