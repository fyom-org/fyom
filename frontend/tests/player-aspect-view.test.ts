import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import { nextTick } from 'vue';

const mediaInfo = {
  duration: 100,
  tracks: [
    {
      id: 1,
      type: 'video',
      codec: 'h264',
      name: '',
      language: '',
      width: 1920,
      height: 1080,
      sampleRate: 0,
      channels: 0,
      profile: 0,
      level: 0,
      bitDepth: 0,
      extra: new Uint8Array(),
    },
  ],
  chapters: [],
  videoTrack: 1,
  audioTrack: null,
  subtitleTrack: null,
  decoder: 'test',
  backend: 'webcodecs',
  renderer: 'webgl2',
  hardwarePreference: '',
};

const fakePlayer = {
  info: mediaInfo,
  addEventListener: vi.fn(),
  open: vi.fn(async () => mediaInfo),
  play: vi.fn(async () => undefined),
  pause: vi.fn(async () => undefined),
  seek: vi.fn(async () => undefined),
  selectAudio: vi.fn(async () => undefined),
  selectSubtitle: vi.fn(async () => undefined),
  addSubtitle: vi.fn(async () => undefined),
  destroy: vi.fn(async () => undefined),
  capture: vi.fn(async () => new Blob()),
};

vi.mock('@aimessoft/liberika-web', () => ({
  AudioSession: class {},
  Player: {
    create: vi.fn(async () => fakePlayer),
  },
}));

vi.mock('@/lib/player/capability', () => ({
  probePlaybackCapability: () => ({ missing: [] }),
  probeWebGL2InWorker: async () => true,
}));

vi.mock('@/api/library', () => ({
  getApiErrorMessage: (_err: unknown, fallback: string) => fallback,
  getMediaDetail: vi.fn(async () => ({
    id: 'm1',
    title: 'Test Movie',
    type: 'movie',
    stream_url: '/api/v1/media/m1/stream',
    file_name: 'test.mkv',
  })),
  getMediaProgressSilent: vi.fn(async () => null),
  setMediaProgress: vi.fn(async () => undefined),
  getEpisodes: vi.fn(async () => []),
  getExternalSubtitles: vi.fn(async () => []),
  getExternalSubtitleText: vi.fn(async () => ''),
  playExternalMedia: vi.fn(async () => undefined),
}));

import i18n from '@/plugins/i18n';
import PlayerView from '@/views/PlayerView.vue';

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/play/:id', component: PlayerView }],
  });
}

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  fakePlayer.open.mockClear();
});

describe('PlayerView aspect ratio control', () => {
  it('scales the video canvas for a chosen ratio and restores auto', async () => {
    const pinia = createPinia();
    const router = makeRouter();
    router.push('/play/m1');
    await router.isReady();
    const wrapper = mount(PlayerView, {
      global: { plugins: [pinia, i18n, router] },
    });
    await flushPromises();
    await nextTick();

    const select = wrapper.find('label[title="Aspect ratio"] select');
    expect(select.exists()).toBe(true);
    const canvas = wrapper.find('.video-canvas');

    await select.setValue('4:3');
    await nextTick();
    expect(canvas.attributes('style')).toContain('scale(0.75, 1)');

    await select.setValue('auto');
    await nextTick();
    expect(canvas.attributes('style') ?? '').not.toContain('scale(');

    wrapper.unmount();
  });
});
