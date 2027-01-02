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

async function mountView(path = '/library') {
  const router = makeRouter();
  router.push(path);
  await router.isReady();
  const wrapper = mount(LibraryView, { global: { plugins: [createPinia(), i18n, router] } });
  await flushPromises();
  await flushPromises();
  return wrapper;
}

beforeEach(() => {
  setActivePinia(createPinia());
  window.localStorage.removeItem('fyom-library-density');
  window.localStorage.removeItem('fyom-library-view');
  mockGet.mockReset();
  mockApiRequest.mockReset();
  mockApiRequest.mockResolvedValue(envelope([{ id: 'lib-1', name: 'Movies', type: 'movie' }]));
  mockGet.mockImplementation((url: string) => {
    if (url === '/library/import-jobs/active') {
      return Promise.resolve(envelope({ items: [] }));
    }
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
  it('refreshes loaded cards while an import is active', async () => {
    vi.useFakeTimers();
    const importedMovie = { ...movie, id: 'm2', title: 'Imported Movie' };
    let visibleItems = [movie];
    mockGet.mockImplementation((url: string) => {
      if (url === '/library/import-jobs/active') {
        return Promise.resolve(
          envelope({ items: [{ id: 'job1', library_id: 'lib-1', status: 'running' }] })
        );
      }
      if (url === '/library/genres') return Promise.resolve(envelope({ genres: ['Drama'] }));
      if (url === '/library') {
        return Promise.resolve(
          envelope({
            items: visibleItems,
            total: visibleItems.length,
            page: 1,
            page_size: 20,
            total_pages: 1,
          })
        );
      }
      return Promise.reject(new Error(`unexpected GET ${url}`));
    });

    const wrapper = await mountView();
    expect(wrapper.text()).toContain('A Movie');
    visibleItems = [movie, importedMovie];
    await vi.advanceTimersByTimeAsync(2500);
    await flushPromises();
    await flushPromises();
    expect(wrapper.text()).toContain('Imported Movie');
    wrapper.unmount();
    vi.useRealTimers();
  });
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
    expect(wrapper.find('.media-card .status-line .status-badge').text()).toBe('Watching');
    expect(wrapper.find('.media-card .status-dot').exists()).toBe(true);
    expect(wrapper.find('.media-card .meta-row .status-badge').exists()).toBe(false);
    wrapper.unmount();
  });

  it('uses the same want-to-watch wording in the filter and card', async () => {
    const wrapper = await mountView();
    const statusButtons = wrapper.findAll('.status-filter-group .filter-btn');
    expect(statusButtons[2].text()).toBe('Want to watch');
    wrapper.unmount();
  });

  it('loads every page of a status filter', async () => {
    mockGet.mockImplementation((url: string, options?: { query?: Record<string, unknown> }) => {
      if (url === '/library/genres') return Promise.resolve(envelope({ genres: [] }));
      if (url === '/library/by-status') {
        const page = Number(options?.query?.page ?? 1);
        return Promise.resolve(
          envelope({
            items: [
              {
                id: `watching-${page}`,
                type: 'movie',
                title: `Watching ${page}`,
                user_status: 'watching',
              },
            ],
            total: 2,
            page,
            limit: 1,
          })
        );
      }
      return Promise.reject(new Error(`unexpected GET ${url}`));
    });

    const wrapper = await mountView();
    const statusButtons = wrapper.findAll('.status-filter-group .filter-btn');
    await statusButtons[1].trigger('click');
    await flushPromises();
    await flushPromises();

    expect(wrapper.text()).toContain('Watching 1');
    expect(wrapper.find('.search-wrap').exists()).toBe(false);
    expect(wrapper.find('.load-more-btn').exists()).toBe(true);
    expect(mockGet).toHaveBeenCalledWith(
      '/library/by-status',
      expect.objectContaining({ query: expect.objectContaining({ status: 'watching', page: 1 }) })
    );

    await wrapper.find('.load-more-btn').trigger('click');
    await flushPromises();
    await flushPromises();

    expect(wrapper.text()).toContain('Watching 2');
    expect(mockGet).toHaveBeenCalledWith(
      '/library/by-status',
      expect.objectContaining({ query: expect.objectContaining({ status: 'watching', page: 2 }) })
    );
    wrapper.unmount();
  });

  it('scopes status filtering to the library in the route', async () => {
    mockGet.mockImplementation((url: string, options?: { query?: Record<string, unknown> }) => {
      if (url === '/library/genres') return Promise.resolve(envelope({ genres: [] }));
      if (url === '/library/by-status') {
        return Promise.resolve(
          envelope({
            items: [],
            total: 0,
            page: Number(options?.query?.page ?? 1),
            limit: 20,
          })
        );
      }
      return Promise.reject(new Error(`unexpected GET ${url}`));
    });

    const wrapper = await mountView('/library/lib-1');
    const statusButtons = wrapper.findAll('.status-filter-group .filter-btn');
    await statusButtons[1].trigger('click');
    await flushPromises();
    await flushPromises();

    expect(mockGet).toHaveBeenCalledWith(
      '/library/by-status',
      expect.objectContaining({
        query: expect.objectContaining({
          status: 'watching',
          page: 1,
          library_id: 'lib-1',
        }),
      })
    );
    wrapper.unmount();
  });

  it('applies compact card sizing from the stored density', async () => {
    const comfortable = await mountView();
    expect(comfortable.find('.density-btn').exists()).toBe(false);
    expect(comfortable.find('.grid').classes()).toContain('density-comfortable');
    comfortable.unmount();

    window.localStorage.setItem('fyom-library-density', 'compact');
    const compact = await mountView();
    expect(compact.find('.grid').classes()).toContain('density-compact');
    expect(compact.find('.media-card').classes()).toContain('compact');
    compact.unmount();
  });

  it('renders a list from the stored library view', async () => {
    window.localStorage.setItem('fyom-library-view', 'list');
    const wrapper = await mountView();
    expect(wrapper.find('.media-list').exists()).toBe(true);
    expect(wrapper.find('.grid').exists()).toBe(false);
    expect(wrapper.find('.media-card').classes()).toContain('list-layout');
    wrapper.unmount();
  });

  it('falls back to comfortable for an invalid stored density', async () => {
    window.localStorage.setItem('fyom-library-density', 'dense');
    const wrapper = await mountView();
    expect(wrapper.find('.grid').classes()).toContain('density-comfortable');
    expect(wrapper.find('.media-card').classes()).not.toContain('compact');
    wrapper.unmount();
  });

  it('renders localized sort options', async () => {
    const wrapper = await mountView();
    const text = wrapper.find('.sort-select').text();
    expect(text).toContain('Title Z-A');
    expect(text).toContain('Oldest First');
    wrapper.unmount();
  });

  it('hides the title and filters when the poster wall scrolls down', async () => {
    const wrapper = await mountView();
    const scroller = wrapper.get('.library-scroll');
    const chrome = wrapper.get('.library-chrome');
    expect(chrome.attributes('style') ?? '').not.toContain('display: none');
    expect(wrapper.find('.search-input').exists()).toBe(true);
    expect(wrapper.text()).toContain('1 item');

    Object.defineProperty(scroller.element, 'scrollTop', {
      configurable: true,
      writable: true,
      value: 120,
    });
    await scroller.trigger('scroll');
    expect(chrome.attributes('style')).toContain('display: none');

    Object.defineProperty(scroller.element, 'scrollTop', {
      configurable: true,
      writable: true,
      value: 40,
    });
    await scroller.trigger('scroll');
    expect(chrome.attributes('style') ?? '').not.toContain('display: none');
    expect(wrapper.find('.search-input').exists()).toBe(true);
    wrapper.unmount();
  });
});
