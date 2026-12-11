import { describe, it, expect, vi } from 'vitest';
import {
  probePlaybackCapability,
  probeWebGL2InWorker,
  type CapabilityEnv,
} from '@/lib/player/capability';

const fullEnv: CapabilityEnv = {
  isSecureContext: true,
  VideoDecoder: function () {},
  AudioDecoder: function () {},
  OffscreenCanvas: function () {},
  AudioContext: function () {},
  createWebGL2Context: function () {
    return true;
  },
};

describe('probePlaybackCapability', () => {
  it('reports ok when every capability is present', () => {
    expect(probePlaybackCapability(fullEnv)).toEqual({ ok: true, missing: [] });
  });

  it('reports each missing capability', () => {
    expect(probePlaybackCapability({ ...fullEnv, isSecureContext: false }).missing).toEqual([
      'secure_context',
    ]);
    expect(probePlaybackCapability({ ...fullEnv, VideoDecoder: undefined }).missing).toEqual([
      'video_decoder',
    ]);
    expect(probePlaybackCapability({ ...fullEnv, AudioDecoder: undefined }).missing).toEqual([
      'audio_decoder',
    ]);
    expect(probePlaybackCapability({ ...fullEnv, OffscreenCanvas: undefined }).missing).toEqual([
      'offscreen_canvas',
    ]);
    expect(
      probePlaybackCapability({
        ...fullEnv,
        createWebGL2Context: function () {
          return false;
        },
      }).missing
    ).toEqual(['webgl2']);
    expect(probePlaybackCapability({ ...fullEnv, AudioContext: undefined }).missing).toEqual([
      'web_audio',
    ]);
  });

  it('accepts the webkit audio prefix as web audio', () => {
    const env: CapabilityEnv = {
      isSecureContext: true,
      VideoDecoder: function () {},
      AudioDecoder: function () {},
      OffscreenCanvas: function () {},
      webkitAudioContext: function () {},
      createWebGL2Context: function () {
        return true;
      },
    };
    expect(probePlaybackCapability(env).ok).toBe(true);
  });

  it('reports every capability missing for an empty environment', () => {
    expect(probePlaybackCapability({ isSecureContext: false })).toEqual({
      ok: false,
      missing: [
        'secure_context',
        'video_decoder',
        'audio_decoder',
        'offscreen_canvas',
        'webgl2',
        'web_audio',
      ],
    });
  });
});

describe('probeWebGL2InWorker', () => {
  it('resolves false when Worker is unavailable', async () => {
    expect(await probeWebGL2InWorker()).toBe(false);
  });

  it('resolves the worker-reported result', async () => {
    class FakeWorker {
      onmessage: ((event: { data: unknown }) => void) | null = null;
      onerror: (() => void) | null = null;
      postMessage(_msg: unknown): void {
        if (this.onmessage) this.onmessage({ data: true });
      }
      terminate(): void {}
    }
    const url = URL as unknown as Record<string, unknown>;
    const originalCreate = url.createObjectURL;
    const originalRevoke = url.revokeObjectURL;
    url.createObjectURL = function () {
      return 'blob:fake';
    };
    url.revokeObjectURL = function () {};
    vi.stubGlobal('Worker', FakeWorker);
    try {
      expect(await probeWebGL2InWorker()).toBe(true);
    } finally {
      vi.unstubAllGlobals();
      url.createObjectURL = originalCreate;
      url.revokeObjectURL = originalRevoke;
    }
  });
});
