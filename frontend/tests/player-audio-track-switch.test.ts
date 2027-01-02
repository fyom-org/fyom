import { describe, it, expect, vi, beforeEach } from 'vitest';
import { mount, flushPromises } from '@vue/test-utils';
import { createPinia, setActivePinia } from 'pinia';
import { createRouter, createMemoryHistory, type Router } from 'vue-router';
import { nextTick } from 'vue';

function track(partial: {
  id: number;
  type: string;
  codec: string;
  name?: string;
  language?: string;
  subtitleSupported?: boolean;
  width?: number;
  height?: number;
}) {
  return {
    name: '',
    language: '',
    width: 0,
    height: 0,
    sampleRate: 0,
    channels: 0,
    profile: 0,
    level: 0,
    bitDepth: 0,
    extra: new Uint8Array(),
    ...partial,
  };
}

const mediaInfo = {
  duration: 100,
  tracks: [
    track({ id: 1, type: 'video', codec: 'h264', width: 1920, height: 1080 }),
    track({ id: 2, type: 'audio', codec: 'aac', name: 'Japanese', language: 'ja' }),
    track({ id: 3, type: 'audio', codec: 'aac', name: 'English', language: 'en' }),
    track({
      id: 4,
      type: 'subtitle',
      codec: 'subrip',
      name: 'English',
      language: 'en',
      subtitleSupported: true,
    }),
    track({
      id: 5,
      type: 'subtitle',
      codec: 'subrip',
      name: 'Japanese',
      language: 'ja',
      subtitleSupported: true,
    }),
  ],
  chapters: [],
  videoTrack: 1,
  audioTrack: 2 as number | null,
  subtitleTrack: 4 as number | null,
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
  selectAudio: vi.fn(async (id: number | null) => {
    mediaInfo.audioTrack = id;
  }),
  selectSubtitle: vi.fn(async (id: number | null) => {
    mediaInfo.subtitleTrack = id;
  }),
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
    language: 'ja',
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

import { getMediaDetail } from '@/api/library';
import i18n from '@/plugins/i18n';
import PlayerView from '@/views/PlayerView.vue';

function makeRouter(): Router {
  return createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/play/:id', component: PlayerView }],
  });
}

async function mountPlayer() {
  const pinia = createPinia();
  const router = makeRouter();
  router.push('/play/m1');
  await router.isReady();
  const wrapper = mount(PlayerView, {
    global: { plugins: [pinia, i18n, router] },
  });
  await flushPromises();
  await nextTick();
  return wrapper;
}

function selectedOptionText(wrapper: Awaited<ReturnType<typeof mountPlayer>>, title: string) {
  const select = wrapper.find(`label[title="${title}"] select`);
  expect(select.exists()).toBe(true);
  const value = (select.element as HTMLSelectElement).value;
  const option = select.findAll('option').find((item) => item.element.value === value);
  return { select, value, text: option?.text() ?? '' };
}

beforeEach(() => {
  localStorage.clear();
  setActivePinia(createPinia());
  mediaInfo.audioTrack = 2;
  mediaInfo.subtitleTrack = 4;
  fakePlayer.open.mockClear();
  fakePlayer.selectAudio.mockClear();
  fakePlayer.selectSubtitle.mockClear();
  vi.mocked(getMediaDetail).mockResolvedValue({
    id: 'm1',
    title: 'Test Movie',
    type: 'movie',
    language: 'ja',
    stream_url: '/api/v1/media/m1/stream',
    file_name: 'test.mkv',
  });
});

describe('PlayerView audio and subtitle track labels', () => {
  it('shows the newly selected audio track name after a switch', async () => {
    const wrapper = await mountPlayer();
    const before = selectedOptionText(wrapper, 'Audio tracks');
    expect(before.value).toBe('2');
    expect(before.text).toContain('Japanese');

    await before.select.setValue('3');
    await flushPromises();
    await nextTick();

    expect(fakePlayer.selectAudio).toHaveBeenCalledWith(3);
    const after = selectedOptionText(wrapper, 'Audio tracks');
    expect(after.value).toBe('3');
    expect(after.text).toContain('English');

    wrapper.unmount();
  });

  it('shows the preferred default audio track after open', async () => {
    vi.mocked(getMediaDetail).mockResolvedValue({
      id: 'm1',
      title: 'Test Movie',
      type: 'movie',
      language: 'en',
      stream_url: '/api/v1/media/m1/stream',
      file_name: 'test.mkv',
    });

    const wrapper = await mountPlayer();
    expect(fakePlayer.selectAudio).toHaveBeenCalledWith(3);
    const selected = selectedOptionText(wrapper, 'Audio tracks');
    expect(selected.value).toBe('3');
    expect(selected.text).toContain('English');

    wrapper.unmount();
  });

  it('shows the newly selected embedded subtitle name after a switch', async () => {
    const wrapper = await mountPlayer();
    const before = selectedOptionText(wrapper, 'Subtitles');
    expect(before.value).toBe('4');
    expect(before.text).toContain('English');

    await before.select.setValue('5');
    await flushPromises();
    await nextTick();

    expect(fakePlayer.selectSubtitle).toHaveBeenCalledWith(5);
    const after = selectedOptionText(wrapper, 'Subtitles');
    expect(after.value).toBe('5');
    expect(after.text).toContain('Japanese');

    wrapper.unmount();
  });
});
