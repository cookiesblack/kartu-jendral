// Semua suara dibuat langsung di browser, tanpa berkas audio.

const KEY = "jendral.suara";
let on = localStorage.getItem(KEY) !== "mati";
let ctx: AudioContext | undefined;
let out: AudioNode; // pembatas, supaya bunyi yang bertumpuk tidak pecah

// Browser baru mengizinkan suara setelah sentuhan pertama.
window.addEventListener("pointerdown", () => {
  if (!ctx) {
    ctx = new AudioContext();
    out = new DynamicsCompressorNode(ctx, { threshold: -14, ratio: 12, attack: 0.002, release: 0.15 });
    out.connect(ctx.destination);
  }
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
  osc.connect(gain).connect(out);
  osc.start(t);
  osc.stop(t + length);
}

function noise(at: number, length: number, volume: number, freq: number, type: BiquadFilterType) {
  if (!on || !ctx || ctx.state !== "running") return;
  const buffer = ctx.createBuffer(1, ctx.sampleRate * length, ctx.sampleRate);
  const data = buffer.getChannelData(0);
  for (let i = 0; i < data.length; i++) data[i] = (Math.random() * 2 - 1) * (1 - i / data.length) ** 3;
  const src = ctx.createBufferSource();
  src.buffer = buffer;
  const filter = ctx.createBiquadFilter();
  filter.type = type;
  filter.frequency.value = freq;
  const gain = ctx.createGain();
  gain.gain.value = volume;
  src.connect(filter).connect(gain).connect(out);
  src.start(ctx.currentTime + at);
}

// Kocokan: deretan bunyi kartu pendek yang jaraknya acak.
function riffle() {
  for (let t = 0; t < 0.4; t += 0.014 + Math.random() * 0.022) noise(t, 0.03, 0.1 + Math.random() * 0.14, 2200 + Math.random() * 1800, "bandpass");
}

const slap = () => noise(0, 0.09, 0.5, 1500, "bandpass");

// Dentuman: nada rendah yang turun, ditambah desis pendek.
function drum(at: number, volume = 0.5) {
  if (!on || !ctx || ctx.state !== "running") return;
  const t = ctx.currentTime + at;
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.frequency.setValueAtTime(150, t);
  osc.frequency.exponentialRampToValueAtTime(42, t + 0.3);
  gain.gain.setValueAtTime(volume, t);
  gain.gain.exponentialRampToValueAtTime(0.0001, t + 0.45);
  osc.connect(gain).connect(out);
  osc.start(t);
  osc.stop(t + 0.45);
  noise(at, 0.08, volume * 0.5, 900, "lowpass");
}

const chord = (freqs: number[], at: number, length: number, volume = 0.07) =>
  freqs.forEach((f) => (tone(f, at, length, volume, "sawtooth"), tone(f * 1.005, at, length, volume * 0.6, "triangle")));

export const sounds = {
  play: slap,
  shuffle: riffle,
  deal: () => noise(0, 0.05, 0.22, 2600, "bandpass"),
  pass: () => tone(150, 0, 0.14, 0.12, "sine"),
  turn: () => (tone(660, 0, 0.16), tone(880, 0.1, 0.22)),
  warn: () => (tone(520, 0, 0.1, 0.08, "square"), tone(520, 0.14, 0.1, 0.08, "square")),
  win: () => {
    [0, 0.36, 0.72].forEach((t) => drum(t, 0.4));
    [523, 659, 784, 1047, 1319].forEach((f, i) => tone(f, i * 0.12, 0.35, 0.13));
    chord([523, 659, 784], 0.72, 1.3);
    noise(0.72, 1, 0.16, 5000, "highpass");
  },
  lose: () => {
    drum(0, 0.4);
    [392, 370, 349, 262].forEach((f, i) => tone(f, i * 0.28, i === 3 ? 0.9 : 0.3, 0.1, "sawtooth"));
  },
  jendral: () => {
    for (let i = 0; i < 12; i++) drum(i * 0.055, 0.12 + i * 0.025); // gulungan drum
    drum(0.74, 0.7);
    chord([262, 392, 523], 0.74, 0.35);
    chord([349, 440, 698], 1.1, 0.35);
    chord([392, 523, 659, 1047], 1.46, 1.6, 0.08);
    [0.74, 1.1, 1.46].forEach((t) => noise(t, 0.9, 0.2, 5000, "highpass"));
    [1568, 2093, 2637, 3136].forEach((f, i) => tone(f, 1.6 + i * 0.1, 0.4, 0.05));
  },
  kenaJendral: () => {
    drum(0, 0.8);
    noise(0, 0.9, 0.5, 260, "lowpass");
    chord([196, 233, 277], 0.02, 0.8, 0.07);
    [262, 247, 233, 175].forEach((f, i) => tone(f, 0.7 + i * 0.3, i === 3 ? 1 : 0.32, 0.1, "sawtooth"));
  },
};
