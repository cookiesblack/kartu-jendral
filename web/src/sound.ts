// Semua suara dibuat langsung di browser, tanpa berkas audio.

const KEY = "jendral.suara";
let on = localStorage.getItem(KEY) !== "mati";
let ctx: AudioContext | undefined;

// Browser baru mengizinkan suara setelah sentuhan pertama.
window.addEventListener("pointerdown", () => {
  ctx ??= new AudioContext();
  if (ctx.state === "suspended") ctx.resume();
});

export const soundOn = () => on;
export function setSound(value: boolean) {
  on = value;
  localStorage.setItem(KEY, value ? "nyala" : "mati");
}

function tone(freq: number, at: number, length: number, volume = 0.12, type: OscillatorType = "triangle") {
  if (!on || !ctx || ctx.state !== "running") return;
  const t = ctx.currentTime + at;
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.type = type;
  osc.frequency.value = freq;
  gain.gain.setValueAtTime(0, t);
  gain.gain.linearRampToValueAtTime(volume, t + 0.01);
  gain.gain.exponentialRampToValueAtTime(0.0001, t + length);
  osc.connect(gain).connect(ctx.destination);
  osc.start(t);
  osc.stop(t + length);
}

function slap() {
  if (!on || !ctx || ctx.state !== "running") return;
  const length = 0.09;
  const buffer = ctx.createBuffer(1, ctx.sampleRate * length, ctx.sampleRate);
  const data = buffer.getChannelData(0);
  for (let i = 0; i < data.length; i++) data[i] = (Math.random() * 2 - 1) * (1 - i / data.length) ** 3;
  const src = ctx.createBufferSource();
  src.buffer = buffer;
  const filter = ctx.createBiquadFilter();
  filter.type = "bandpass";
  filter.frequency.value = 1500;
  const gain = ctx.createGain();
  gain.gain.value = 0.5;
  src.connect(filter).connect(gain).connect(ctx.destination);
  src.start();
}

export const sounds = {
  play: slap,
  pass: () => tone(150, 0, 0.14, 0.12, "sine"),
  turn: () => (tone(660, 0, 0.16), tone(880, 0.1, 0.22)),
  warn: () => (tone(520, 0, 0.1, 0.08, "square"), tone(520, 0.14, 0.1, 0.08, "square")),
  win: () => [523, 659, 784, 1047].forEach((f, i) => tone(f, i * 0.13, 0.35)),
  lose: () => [392, 330, 262].forEach((f, i) => tone(f, i * 0.17, 0.3, 0.1)),
};
