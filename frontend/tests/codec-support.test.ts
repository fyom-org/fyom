import { describe, it, expect } from 'vitest';
import {
  probeCodecSupport,
  type CodecSupportEnv,
} from '@/lib/player/codecSupport';

function fakeDecoder(accept: (codec: string) => boolean): CodecSupportEnv {
  return {
    isConfigSupported: async (config: Record<string, unknown>) => ({
      supported: accept(String(config.codec)),
    }),
  } as unknown as CodecSupportEnv;
}

function envWith(
  videoAccept: (codec: string) => boolean,
  audioAccept: (codec: string) => boolean,
): CodecSupportEnv {
  return {
    VideoDecoder: fakeDecoder(videoAccept),
    AudioDecoder: fakeDecoder(audioAccept),
  } as unknown as CodecSupportEnv;
}

const acceptAll = envWith(
  () => true,
  () => true,
);

describe('probeCodecSupport', () => {
  it('reports supported for accepted h264/aac configs', async () => {
    const result = await probeCodecSupport(
      { videoCodec: 'h264', audioCodec: 'aac', width: 1920, height: 1080 },
      acceptAll,
    );
    expect(result).toEqual({ video: 'supported', audio: 'supported' });
  });

  it('reports unsupported when every HEVC config is rejected (WebView2-style)', async () => {
    const env = envWith(
      (codec) => codec.startsWith('avc1'),
      () => true,
    );
    const result = await probeCodecSupport(
      { videoCodec: 'hevc', audioCodec: 'flac', width: 1920, height: 1040 },
      env,
    );
    expect(result.video).toBe('unsupported');
    expect(result.audio).toBe('supported');
  });

  it('accepts HEVC via the Main10 representative when Main is rejected', async () => {
    const env = envWith(
      (codec) => codec.startsWith('hvc1.2.'),
      () => true,
    );
    const result = await probeCodecSupport({ videoCodec: 'x265' }, env);
    expect(result.video).toBe('supported');
  });

  it('normalizes NFO spellings (AC-3, DTS-HD) to unsupported audio', async () => {
    expect(
      (await probeCodecSupport({ audioCodec: 'AC-3' }, acceptAll)).audio,
    ).toBe('unsupported');
    expect(
      (await probeCodecSupport({ audioCodec: 'DTS-HD Master Audio' }, acceptAll))
        .audio,
    ).toBe('unsupported');
  });

  it('reports unsupported for video families with no in-page mapping', async () => {
    expect(
      (await probeCodecSupport({ videoCodec: 'wmv3' }, acceptAll)).video,
    ).toBe('unsupported');
    expect(
      (await probeCodecSupport({ videoCodec: 'prores' }, acceptAll)).video,
    ).toBe('unsupported');
  });

  it('returns unknown for empty or unrecognized codec names', async () => {
    expect(await probeCodecSupport({}, acceptAll)).toEqual({
      video: 'unknown',
      audio: 'unknown',
    });
    expect(
      await probeCodecSupport(
        { videoCodec: 'somefuturecodec', audioCodec: 'Dolby Digital' },
        acceptAll,
      ),
    ).toEqual({ video: 'unknown', audio: 'unknown' });
  });

  it('returns unknown (not unsupported) when decoder interfaces are absent', async () => {
    const result = await probeCodecSupport(
      { videoCodec: 'hevc', audioCodec: 'aac' },
      {},
    );
    expect(result).toEqual({ video: 'unknown', audio: 'unknown' });
  });

  it('treats a throwing isConfigSupported as unknown', async () => {
    const env = {
      VideoDecoder: {
        isConfigSupported: async () => {
          throw new Error('boom');
        },
      },
    } as unknown as CodecSupportEnv;
    const result = await probeCodecSupport({ videoCodec: 'h264' }, env);
    expect(result.video).toBe('unknown');
  });
});
