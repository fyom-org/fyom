import { describe, it, expect, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createRouter, createMemoryHistory } from 'vue-router';
import i18n from '@/plugins/i18n';
import ProfileView from '@/views/ProfileView.vue';
import { useUserStore } from '@/stores/user';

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

beforeEach(() => {
  setActivePinia(createPinia());
  window.localStorage.removeItem('fyom-library-density');
  window.localStorage.removeItem('fyom-library-view');
});

describe('ProfileView library density', () => {
  it('persists density from the profile preferences', async () => {
    const wrapper = await mountProfile();
    const buttons = wrapper.findAll('.density-btn');
    expect(buttons).toHaveLength(2);
    expect(buttons[0].attributes('aria-pressed')).toBe('true');

    await buttons[1].trigger('click');
    expect(window.localStorage.getItem('fyom-library-density')).toBe('compact');
    expect(buttons[1].attributes('aria-pressed')).toBe('true');
    wrapper.unmount();

    const restored = await mountProfile();
    expect(restored.findAll('.density-btn')[1].attributes('aria-pressed')).toBe('true');
    restored.unmount();
  });

  it('persists list view from the profile preferences', async () => {
    const wrapper = await mountProfile();
    const buttons = wrapper.findAll('.view-btn');
    expect(buttons).toHaveLength(2);
    expect(buttons[0].attributes('aria-pressed')).toBe('true');

    await buttons[1].trigger('click');
    expect(window.localStorage.getItem('fyom-library-view')).toBe('list');
    expect(buttons[1].attributes('aria-pressed')).toBe('true');
    wrapper.unmount();

    const restored = await mountProfile();
    expect(restored.findAll('.view-btn')[1].attributes('aria-pressed')).toBe('true');
    restored.unmount();
  });
});
