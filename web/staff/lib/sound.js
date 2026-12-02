// A short tone with each result, so staff hear the outcome in a noisy venue.
// Reuses one AudioContext so gate scans never leak audio handles, and resumes
// suspended contexts unlocked on the operator's tap.
let audio = null;
let audioCtor = null;

function getContext(Ctx) {
  if (!audio || audioCtor !== Ctx || audio.state === 'closed') {
    audio = new Ctx();
    audioCtor = Ctx;
  }
  if (audio.state === 'suspended') {
    audio.resume?.();
  }
  return audio;
}

export function unlockAudio(Ctx = globalThis.AudioContext) {
  try {
    getContext(Ctx);
  } catch {
    // Silent if audio is unavailable.
  }
}

export function beep(ok, Ctx = globalThis.AudioContext) {
  try {
    const ctx = getContext(Ctx);
    const tones = ok ? [880, 1320] : [220];
    tones.forEach((freq, i) => {
      const osc = ctx.createOscillator();
      osc.frequency.value = freq;
      osc.connect(ctx.destination);
      osc.start(ctx.currentTime + i * 0.15);
      osc.stop(ctx.currentTime + i * 0.15 + 0.12);
    });
  } catch {
    // No audio: the colour, icon and text still show the result.
  }
}
