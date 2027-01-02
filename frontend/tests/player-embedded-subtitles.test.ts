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
    {
      id: 2,
      type: 'subtitle',
      codec: 'subrip',
      subtitleSupported: true,
      name: 'English',
      language: 'en',
      width: 0,
      height: 0,
      sampleRate: 0,
      channels: 0,
      profile: 0,
      level: 0,
      bitDepth: 0,
      extra: new Uint8Array(),
    },
    {
      id: 3,
      type: 'subtitle',
      codec: 'webvtt',
      subtitleSupported: true,
      name: 'Japanese',
      language: 'ja',
      width: 0,
      height: 0,
      sampleRate: 0,
      channels: 0,
      profile: 0,
      level: 0,
      bitDepth: 0,
      extra: new Uint8Array(),
    },
    {
      id: 4,
      type: 'subtitle',
      codec: 'hdmv_pgs_subtitle',
      subtitleSupported: true,
      name: 'Chinese',
      language: 'zh',
      width: 0,
      height: 0,
      sampleRate: 0,
      channels: 0,
      profile: 0,
      level: 0,
      bitDepth: 0,
      extra: new Uint8Array(),
    },
    {
      id: 5,
      type: 'subtitle',
      codec: 'dvd_subtitle',
      subtitleSupported: false,
      name: 'Unsupported',
      language: 'fr',
      width: 0,
      height: 0,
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
  subtitleTrack: 2,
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
  fakePlayer.selectSubtitle.mockClear();
});

describe('PlayerView embedded subtitles', () => {
  it('lists playable SubRip, WebVTT and PGS tracks and hides unsupported ones', async () => {
    const pinia = createPinia();
    const router = makeRouter();
    router.push('/play/m1');
    await router.isReady();
    const wrapper = mount(PlayerView, {
      global: { plugins: [pinia, i18n, router] },
    });
    await flushPromises();
    await nextTick();

    const select = wrapper.find('label[title="Subtitles"] select');
    expect(select.exists()).toBe(true);
    const labels = select.findAll('option').map((option) => option.text());
    expect(labels.some((label) => label.includes('subrip'))).toBe(true);
    expect(labels.some((label) => label.includes('webvtt'))).toBe(true);
    expect(labels.some((label) => label.includes('hdmv_pgs_subtitle'))).toBe(true);
    expect(labels.some((label) => label.includes('dvd_subtitle'))).toBe(false);

    wrapper.unmount();
  });
});
