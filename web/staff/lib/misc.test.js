import { afterEach, describe, expect, it, vi } from 'vitest';
import { money, when } from './format';
import { beep, unlockAudio } from './sound';

describe('format', () => {
  it('formats money and Dhaka times', () => {
    expect(money(155000)).toMatch(/1,550\.00/);
    expect(money(5, 'USD')).toBe('$0.05');
    expect(when('2027-02-14T13:30:00Z')).toMatch(/14 Feb 2027.*19:30/);
    expect(when(null)).toBe('—');
  });
});

describe('beep', () => {
  it('reuses one AudioContext, resumes when suspended, and plays tones', () => {
    const freqs = [];
    let instances = 0;
    const resume = vi.fn();
    class Ctx {
      currentTime = 0;
      destination = {};
      state = 'suspended';
      resume = resume;
      constructor() {
        instances++;
      }
      createOscillator() {
        const o = { frequency: {}, connect: vi.fn(), start: vi.fn(), stop: vi.fn() };
        freqs.push(o);
        return o;
      }
    }
    unlockAudio(Ctx);
    beep(true, Ctx);
    beep(false, Ctx);
    expect(instances).toBe(1);
    expect(resume).toHaveBeenCalledTimes(3);
    expect(freqs.map((o) => o.frequency.value)).toEqual([880, 1320, 220]);

    // Recreates if the context was closed.
    class ClosedCtx {
      currentTime = 0;
      destination = {};
      state = 'closed';
      createOscillator() {
        return { frequency: {}, connect: vi.fn(), start: vi.fn(), stop: vi.fn() };
      }
    }
    beep(true, ClosedCtx);
    beep(true, ClosedCtx);
  });

  it('is silent when audio is unavailable', () => {
    expect(() => unlockAudio(undefined)).not.toThrow();
    expect(() => beep(true, undefined)).not.toThrow();
  });
});

describe('deviceId', () => {
  afterEach(() => {
    vi.restoreAllMocks();
    vi.resetModules();
    window.localStorage.clear();
  });

  it('creates one ID and keeps it', async () => {
    const { deviceId } = await import('./device');
    const id = deviceId();
    expect(id).toMatch(/^dev-[0-9a-f-]{36}$/);
    expect(deviceId()).toBe(id);
  });

  it('falls back to memory when storage is blocked', async () => {
    vi.spyOn(Storage.prototype, 'getItem').mockImplementation(() => {
      throw new Error('blocked');
    });
    const { deviceId } = await import('./device');
    const id = deviceId();
    expect(deviceId()).toBe(id);
  });
});
