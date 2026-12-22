import { describe, it, expect, vi, beforeEach } from 'vitest';
import { flushPromises, mount, type DOMWrapper, type VueWrapper } from '@vue/test-utils';

const mockGet = vi.fn();
const mockPost = vi.fn();
const mockPut = vi.fn();
const mockDelete = vi.fn();
const mockConfirm = vi.fn();
const mockNotifySuccess = vi.fn();
const mockNotifyError = vi.fn();

vi.mock('@/api/request', () => ({
  authRequest: {
    get: (...args: unknown[]) => mockGet(...args),
    post: (...args: unknown[]) => mockPost(...args),
    put: (...args: unknown[]) => mockPut(...args),
    delete: (...args: unknown[]) => mockDelete(...args),
  },
  apiRequest: { get: vi.fn(), post: vi.fn() },
}));

vi.mock('@/composables/useNotifications', () => ({
  useNotifications: () => ({
    confirmDialog: (...args: unknown[]) => mockConfirm(...args),
    notifyError: (...args: unknown[]) => mockNotifyError(...args),
    notifySuccess: (...args: unknown[]) => mockNotifySuccess(...args),
  }),
}));

import i18n from '@/plugins/i18n';
import UsersView from '@/views/admin/UsersView.vue';

function envelope(payload: unknown) {
  return { data: { code: 0, message: 'ok', data: payload }, status: 200, statusText: 'OK' };
}

const users = [
  {
    id: 'admin-1',
    username: 'alice',
    role: 'admin',
    disabled: false,
    preferred_language: 'en',
    oidc: false,
    current: true,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
  {
    id: 'user-1',
    username: 'bob',
    role: 'user',
    disabled: false,
    preferred_language: 'en',
    oidc: false,
    current: false,
    created_at: '2026-01-02T00:00:00Z',
    updated_at: '2026-01-02T00:00:00Z',
  },
  {
    id: 'oidc-1',
    username: 'carol',
    role: 'user',
    disabled: true,
    preferred_language: 'en',
    oidc: true,
    current: false,
    created_at: '2026-01-03T00:00:00Z',
    updated_at: '2026-01-03T00:00:00Z',
  },
  {
    id: 'guest-1',
    username: 'guest',
    role: 'guest',
    disabled: true,
    preferred_language: '',
    oidc: false,
    current: false,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
  },
];

beforeEach(() => {
  mockGet.mockReset();
  mockPost.mockReset();
  mockPut.mockReset();
  mockDelete.mockReset();
  mockConfirm.mockReset();
  mockNotifySuccess.mockReset();
  mockNotifyError.mockReset();
  mockConfirm.mockResolvedValue(true);
  mockGet.mockResolvedValue(envelope(users));
  mockPost.mockResolvedValue(envelope({ ...users[1], id: 'new-user', username: 'dave' }));
  mockPut.mockResolvedValue(envelope(users[1]));
  mockDelete.mockResolvedValue(envelope({ id: 'user-1' }));
});

async function mountView() {
  const wrapper = mount(UsersView, { global: { plugins: [i18n] } });
  await flushPromises();
  await flushPromises();
  return wrapper;
}

function buttonByText(wrapper: VueWrapper | DOMWrapper<Element>, text: string) {
  return wrapper.findAll('button').find((button) => button.text().trim() === text);
}

describe('admin user management page', () => {
  it('loads users and excludes guest from account stats', async () => {
    const wrapper = await mountView();
    expect(mockGet).toHaveBeenCalledWith('/admin/users');
    expect(wrapper.text()).toContain('alice');
    expect(wrapper.text()).toContain('bob');
    expect(wrapper.text()).toContain('carol');

    const chips = wrapper.findAll('.stat-chip').map((chip) => chip.text());
    expect(chips[0]).toContain('3');
    expect(chips[0]).not.toContain('4');
    expect(chips[1]).toContain('1');
    expect(chips[2]).toContain('1');

    const rows = wrapper.findAll('.users-table tbody tr');
    const alice = rows.find((row) => row.text().includes('alice'))!;
    const bob = rows.find((row) => row.text().includes('bob'))!;
    const guest = rows.find((row) => row.text().includes('guest'))!;
    expect(alice.find('button.small-btn').attributes('disabled')).toBeDefined();
    expect(bob.find('button.small-btn').attributes('disabled')).toBeUndefined();
    expect(guest.find('button.small-btn').attributes('disabled')).toBeDefined();
    expect(guest.text()).toContain('Guest');
    const aliceReset = alice.findAll('button').find((b) => b.text() === 'Reset password')!;
    expect(aliceReset.attributes('disabled')).toBeDefined();
    expect(wrapper.find('.user-name-row .you-badge').text()).toBe('You');
    wrapper.unmount();
  });

  it('filters by search, role, and status', async () => {
    const wrapper = await mountView();
    await wrapper.find('#admin-user-search').setValue('carol');
    expect(wrapper.findAll('.users-table tbody tr')).toHaveLength(1);
    expect(wrapper.text()).toContain('carol');

    await wrapper.find('#admin-user-search').setValue('');
    await wrapper.find('#admin-user-role').setValue('admin');
    expect(wrapper.findAll('.users-table tbody tr')).toHaveLength(1);
    expect(wrapper.text()).toContain('alice');

    await wrapper.find('#admin-user-role').setValue('');
    await wrapper.find('#admin-user-status').setValue('disabled');
    const rows = wrapper.findAll('.users-table tbody tr');
    expect(rows.some((row) => row.text().includes('carol'))).toBe(true);
    expect(rows.some((row) => row.text().includes('bob'))).toBe(false);
    wrapper.unmount();
  });

  it('creates a user with role and password', async () => {
    const wrapper = await mountView();
    await buttonByText(wrapper, '+ New User')!.trigger('click');
    expect(wrapper.find('#user-username').exists()).toBe(true);

    await wrapper.find('#user-username').setValue('dave');
    await wrapper.find('#user-password').setValue('secret123');
    await wrapper.find('#user-role').setValue('admin');
    await wrapper.find('form').trigger('submit.prevent');
    await flushPromises();
    await flushPromises();

    expect(mockPost).toHaveBeenCalledWith('/admin/users', {
      username: 'dave',
      password: 'secret123',
      role: 'admin',
    });
    expect(mockNotifySuccess).toHaveBeenCalledWith('User created.');
    wrapper.unmount();
  });

  it('blocks editing the current account but edits another user', async () => {
    const wrapper = await mountView();
    const alice = wrapper.findAll('.users-table tbody tr').find((r) => r.text().includes('alice'))!;
    const aliceEdit = buttonByText(alice, 'Edit')!;
    expect(aliceEdit.attributes('disabled')).toBeDefined();
    await aliceEdit.trigger('click');
    expect(wrapper.find('#user-role').exists()).toBe(false);

    const bob = wrapper.findAll('.users-table tbody tr').find((r) => r.text().includes('bob'))!;
    await buttonByText(bob, 'Edit')!.trigger('click');
    expect((wrapper.find('#user-username').element as HTMLInputElement).disabled).toBe(true);
    expect((wrapper.find('#user-role').element as HTMLSelectElement).disabled).toBe(false);
    expect(
      (buttonByText(wrapper, '+ New User')!.element as HTMLButtonElement).disabled
    ).toBe(true);

    await wrapper.find('#user-role').setValue('admin');
    await wrapper.find('.switch-field input').setValue(true);
    await wrapper.find('form').trigger('submit.prevent');
    await flushPromises();
    await flushPromises();

    expect(mockPut).toHaveBeenCalledWith('/admin/users/user-1', {
      role: 'admin',
      disabled: true,
    });
    expect(mockNotifySuccess).toHaveBeenCalledWith('User updated.');
    wrapper.unmount();
  });

  it('resets a local password but hides reset for OIDC users', async () => {
    const wrapper = await mountView();
    const rows = wrapper.findAll('.users-table tbody tr');
    const bob = rows.find((r) => r.text().includes('bob'))!;
    const carol = rows.find((r) => r.text().includes('carol'))!;
    expect(carol.findAll('button').some((b) => b.text() === 'Reset password')).toBe(false);

    await buttonByText(bob, 'Reset password')!.trigger('click');
    await wrapper.find('#reset-password').setValue('newsecret123');
    await wrapper.find('.reset-card form').trigger('submit.prevent');
    await flushPromises();
    await flushPromises();

    expect(mockPut).toHaveBeenCalledWith('/admin/users/user-1/password', {
      password: 'newsecret123',
    });
    expect(mockNotifySuccess).toHaveBeenCalledWith('Password reset.');
    wrapper.unmount();
  });

  it('deletes only after confirmation and does not show password hashes', async () => {
    const wrapper = await mountView();
    expect(wrapper.text()).not.toContain('secret123');

    const row = wrapper.findAll('.users-table tbody tr').find((r) => r.text().includes('bob'))!;
    await buttonByText(row, 'Delete')!.trigger('click');
    await flushPromises();

    expect(mockConfirm).toHaveBeenCalledWith(
      'Delete bob? This permanently removes their watch progress, status, and library permissions.',
      expect.objectContaining({ variant: 'danger' })
    );
    expect(mockDelete).toHaveBeenCalledWith('/admin/users/user-1');
    expect(mockNotifySuccess).toHaveBeenCalledWith('User deleted.');
    wrapper.unmount();
  });
});
