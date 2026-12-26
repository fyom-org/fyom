import { beforeEach, describe, expect, it, vi } from 'vitest';
import { flushPromises, mount } from '@vue/test-utils';

const mockGet = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
  },
}));

import i18n from '@/plugins/i18n';
import SystemView from '@/views/admin/SystemView.vue';

const stats = {
  library: { total_items: 100, movies: 60, shows: 10, episodes: 30 },
  imports: { total: 12, done: 11, running: 1, error: 0 },
  providers: { total: 2, enabled: 2, types: ['local', 's3'] },
  users: { total: 4, admins: 1 },
  storage: { local: 75, s3: 25 },
};

const runningJob = {
  id: 'job-1',
  status: 'running',
  stage: 'importing',
  source_path: '/media/Movies',
  total_items: 100,
  done_items: 40,
  progress: 40,
  created_at: '2026-12-26T10:00:00Z',
  updated_at: '2026-12-26T10:01:00Z',
};

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

beforeEach(() => {
  mockGet.mockReset();
  mockGet.mockImplementation((url: string) => {
    if (url === '/admin/stats') return Promise.resolve(envelope(stats));
    if (url === '/admin/import-jobs') {
      return Promise.resolve(envelope({ items: [runningJob], total: 1 }));
    }
    return Promise.reject(new Error(`unexpected GET ${url}`));
  });
});

describe('Admin SystemView', () => {
  it('surfaces active health and accessible storage percentages', async () => {
    const wrapper = mount(SystemView, { global: { plugins: [i18n] } });
    await flushPromises();

    expect(wrapper.find('.health-copy h2').text()).toBe('Imports in progress');
    expect(wrapper.find('.health-badge').text()).toBe('1 running');
    expect(wrapper.find('.job-status').text()).toBe('Running');
    const localBar = wrapper.find('[role="progressbar"][aria-label="local"]');
    expect(localBar.attributes('aria-valuenow')).toBe('75');
    expect(localBar.attributes('aria-valuemin')).toBe('0');
    expect(localBar.attributes('aria-valuemax')).toBe('100');
    expect(wrapper.find('.storage-count').text()).toContain('75%');
    expect(wrapper.findAll('.stat-card')).toHaveLength(4);
    wrapper.unmount();
  });

  it('keeps loaded statistics visible when a refresh fails', async () => {
    const wrapper = mount(SystemView, { global: { plugins: [i18n] } });
    await flushPromises();
    expect(wrapper.findAll('.stat-card')).toHaveLength(4);

    mockGet.mockImplementation((url: string) => {
      if (url === '/admin/stats') return Promise.reject(new Error('offline'));
      if (url === '/admin/import-jobs') {
        return Promise.resolve(envelope({ items: [runningJob], total: 1 }));
      }
      return Promise.reject(new Error(`unexpected GET ${url}`));
    });
    await wrapper.find('.refresh-btn').trigger('click');
    await flushPromises();

    expect(wrapper.findAll('.stat-card')).toHaveLength(4);
    expect(wrapper.find('.health-copy h2').text()).toBe('Imports in progress');
    expect(wrapper.find('.inline-error').exists()).toBe(true);
    expect(wrapper.find('.inline-error').text()).toContain('Unable to load system health');
    wrapper.unmount();
  });
});
