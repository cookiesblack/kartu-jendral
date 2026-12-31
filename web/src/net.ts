import { useEffect, useState, useSyncExternalStore } from "react";
import type { CardCode, Claim, Duels, Lesson, LessonVerdict, People, Preset, Profile, Reply, Room, TermsDoc } from "./types";

// Satu sambungan WebSocket untuk seluruh aplikasi. Keadaan meja selalu utuh
// dari server, jadi setelah tersambung ulang cukup memakai kiriman terbaru.

export type Status = "connecting" | "online" | "replaced";

/** Layar panduan yang menutupi beranda atau lobi. */
export type Guide = "" | "intro" | "tutorial";

interface State {
  profile: Profile | null; // null berarti belum mendaftar
  status: Status;
  updating: boolean; // server menutup sambungan karena sedang diperbarui
  loaded: boolean; // sudah tahu sedang di room atau tidak
  room: Room | null;
  roomAt: number; // performance.now() saat room diterima
  notice: { id: number; text: string } | null;
  terms: TermsDoc | null; // null berarti belum dimuat
  mustAccept: boolean; // ketentuan harus disetujui dulu sebelum apa pun
  guide: Guide;
  easyNext: boolean; // langsung lawan komputer mudah begitu pemain punya nama
  people: People | null; // papan juara dan teman, null berarti belum dimuat
  duels: Duels;
  duelsAt: number; // performance.now() saat duels diterima
  googleURL: string; // alamat game yang bisa memulai login Google, kosong kalau mati
  account: string; // email akun Google yang sedang dipakai, hanya untuk ditampilkan
  claiming: boolean; // baru kembali dari Google, akunnya sedang dibuka
  newAccount: string | null; // email akun yang belum punya pemain, menunggu nama
  door: { code: string; message: string; pin: boolean; watch?: boolean } | null; // room yang meminta PIN, atau tautan yang belum bisa dimasuki
}

const noDuels: Duels = { incoming: [], outgoing: null };

const TOKEN = "jendral.token";
const PROFILE = "jendral.profil";
const TERMS = "jendral.ketentuan"; // versi yang disetujui di browser ini
const SEEN = "jendral.pengenalan"; // pengenalan sudah pernah dilihat
const ACCOUNT = "jendral.akun"; // email akun Google, tidak pernah disimpan server
const GUEST = "jendral.tamu"; // tamu yang disisihkan selama akun Google dipakai
const BACK = "jendral.kembali"; // alamat sebelum pergi ke Google
const WATCH = "jendral.nonton"; // room yang sedang ditonton di tab ini

// Server melupakan penonton yang terputus, jadi tab ini yang memintanya lagi.
// PIN-nya hanya diingat selama halaman ini terbuka.
let watched = { code: sessionStorage.getItem(WATCH) ?? "", pin: "" };
function remember(code: string, pin = "") {
  watched = { code, pin };
  if (code) sessionStorage.setItem(WATCH, code);
  else sessionStorage.removeItem(WATCH);
}

// Kembali dari Google membawa hasilnya di #google. Alamat semula dipulihkan
// supaya undangan room tidak hilang.
const returned = location.hash.match(/^#google=(\w+)$/)?.[1];
if (returned) history.replaceState(null, "", sessionStorage.getItem(BACK) ?? "/");

function readProfile(): Profile | null {
  try {
    return localStorage.getItem(TOKEN) ? JSON.parse(localStorage.getItem(PROFILE) ?? "null") : null;
  } catch {
    return null;
  }
}

let state: State = {
  profile: readProfile(),
  status: "connecting",
  updating: false,
  loaded: false,
  room: null,
  roomAt: 0,
  notice: null,
  terms: null,
  mustAccept: false,
  guide: localStorage.getItem(SEEN) || location.pathname !== "/" ? "" : "intro",
  easyNext: false,
  people: null,
  duels: noDuels,
  duelsAt: 0,
  googleURL: "",
  account: localStorage.getItem(ACCOUNT) ?? "",
  claiming: returned === "ok",
  newAccount: null,
  door: null,
};
const listeners = new Set<() => void>();

function set(patch: Partial<State>) {
  state = { ...state, ...patch };
  listeners.forEach((f) => f());
}

export function useNet(): State {
  return useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => state,
  );
}

let noticeID = 0;
export function notify(text: string) {
  const id = ++noticeID;
  set({ notice: { id, text } });
  setTimeout(() => state.notice?.id === id && set({ notice: null }), 4000);
}

export const dismissNotice = () => set({ notice: null });

/** Emotikon dari server tidak disimpan di state, hanya diteruskan ke meja yang terbuka. */
type Emote = { seat: number; emoji: string };
const emoteListeners = new Set<(e: Emote) => void>();
export function onEmote(f: (e: Emote) => void) {
  emoteListeners.add(f);
  return () => {
    emoteListeners.delete(f);
  };
}

let socket: WebSocket | null = null;
let attempts = 0;
let retry: ReturnType<typeof setTimeout> | undefined;
let nextID = 0;
let build = ""; // versi server yang pertama kali ditemui halaman ini
const waiting = new Map<number, (r: Reply) => void>();

const lost = (id: number): Reply => ({
  id,
  ok: false,
  code: "offline",
  message: "Sambungan terputus. Coba lagi setelah tersambung.",
});

export function connect() {
  const token = localStorage.getItem(TOKEN);
  if (!token) return;
  clearTimeout(retry);
  dropSocket();
  set({ status: "connecting" });

  const ws = new WebSocket(location.origin.replace(/^http/, "ws") + "/ws");
  socket = ws;
  ws.onopen = () => ws.send(JSON.stringify({ type: "auth", token }));
  ws.onmessage = (e) => {
    const msg = JSON.parse(e.data);
    if (msg.type === "hello") {
      if (build && build !== msg.build) return location.reload(); // kursi dan kartunya tetap di server
      build = msg.build;
    } else if (msg.type === "room") {
      attempts = 0;
      const first = state.status !== "online";
      if (first && !msg.room && watched.code && !location.pathname.startsWith("/r/")) {
        set({ status: "online", updating: false });
        const { code, pin } = watched;
        enterRoom(code, { pin, watch: true }).finally(() => state.loaded || set({ loaded: true }));
        loadPeople();
        return;
      }
      if (!msg.room?.watching) remember("");
      else if (watched.code !== msg.room.code) remember(msg.room.code); // kursinya dilepas server
      set({ status: "online", updating: false, loaded: true, room: msg.room, roomAt: performance.now(), ...(msg.room && { door: null }) });
      if (msg.reason) notify(msg.reason);
      if (first) loadPeople();
    } else if (msg.type === "duel") {
      set({ duels: { incoming: msg.incoming, outgoing: msg.outgoing }, duelsAt: performance.now() });
      if (msg.reason && !state.room) notify(msg.reason);
    } else if (msg.type === "emote") {
      emoteListeners.forEach((f) => f(msg));
    } else if (msg.type === "people") {
      loadPeople();
      if (msg.message && state.room?.status !== "playing") notify(msg.message); // jangan menutupi meja
    } else {
      waiting.get(msg.id)?.(msg);
    }
  };
  ws.onclose = (e) => {
    if (socket !== ws) return;
    dropSocket();
    if (e.code === 4002) {
      set({ status: "replaced" });
    } else if (e.code === 4001) {
      // Database diganti, atau sesinya sudah dihapus.
      forget();
    } else if (e.code === 4003) {
      set({ mustAccept: true });
      loadTerms().catch(() => {});
    } else {
      const updating = e.code === 1012 || state.updating;
      set({ status: "connecting", updating });
      // Selama server diperbarui dicoba terus, dengan jeda yang tidak seragam
      // supaya semua pemain tidak menyambung bersamaan.
      retry = setTimeout(connect, updating ? 700 + Math.random() * 1300 : Math.min(8000, 400 * 2 ** attempts++));
    }
  };
}

function dropSocket() {
  const old = socket;
  socket = null;
  old?.close();
  for (const [id, done] of waiting) done(lost(id));
  waiting.clear();
  if (state.duels !== noDuels) set({ duels: noDuels }); // server ikut membatalkannya
}

export function request(type: string, extra: object = {}): Promise<Reply> {
  const id = ++nextID;
  if (socket?.readyState !== WebSocket.OPEN || state.status !== "online") return Promise.resolve(lost(id));
  socket.send(JSON.stringify({ id, type, ...extra }));
  return new Promise((resolve) => {
    const finish = (r: Reply) => {
      clearTimeout(timer);
      waiting.delete(id);
      resolve(r);
    };
    const timer = setTimeout(() => {
      finish(lost(id));
      connect(); // jawaban tidak datang: sambungan dianggap mati
    }, 6000);
    waiting.set(id, finish);
  });
}

/** Jawaban terbaru sebuah permintaan, diulang tiap every ms selama terlihat. */
export function useFresh(type: string, every: number, extra: object = {}): Reply | null {
  const { status } = useNet();
  const [reply, setReply] = useState<Reply | null>(null);
  const body = JSON.stringify(extra);
  useEffect(() => {
    if (status !== "online") return;
    let live = true;
    const load = async () => {
      if (document.visibilityState !== "visible") return;
      const r = await request(type, JSON.parse(body));
      if (live && r.ok) setReply(r);
    };
    load();
    const t = setInterval(load, every);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [status, type, every, body]);
  return reply;
}

// ask menampilkan pesan server kalau permintaan ditolak.
export async function ask(type: string, extra: object = {}): Promise<boolean> {
  const r = await request(type, extra);
  if (!r.ok && r.message) notify(r.message);
  return r.ok;
}

/**
 * Masuk room. Kalau ber-PIN, layar PIN dibuka. Penolakan untuk tautan undangan
 * tetap terlihat, sedangkan dari beranda cukup pesan singkat.
 */
export async function enterRoom(code: string, how: { pin?: string; link?: boolean; watch?: boolean } = {}) {
  const { watch } = how;
  const r = await request(watch ? "watch" : "join", { code, ...(how.pin && { pin: how.pin }) });
  const message = r.message ?? "Coba lagi sebentar lagi.";
  if (r.ok) {
    set({ door: null });
    if (state.room?.watching) remember(code, how.pin); // yang masih punya kursi langsung duduk lagi
    return;
  }
  if (watch && r.code !== "offline") {
    remember("");
    if (state.room?.watching) set({ room: null }); // tersambung lagi, tapi sudah tidak bisa ditonton
  }
  if (r.code === "pin_required") set({ door: { code, message: "", pin: true, watch } });
  else if (r.code?.startsWith("pin_") || (how.pin && r.code === "offline")) set({ door: { code, message, pin: true, watch } });
  else if (how.link || state.door) set({ door: { code, message, pin: false, watch } });
  else notify(message);
}

export const closeDoor = () => set({ door: null });

/** Menyalin teks. Tanpa HTTPS browser tidak memberi akses clipboard, jadi teksnya disalin dari kolom input. */
export async function copyFrom(input: HTMLInputElement, done: string) {
  try {
    await navigator.clipboard.writeText(input.value);
    return notify(done);
  } catch {
    // Dilanjutkan dengan cara lama.
  }
  input.focus();
  input.setSelectionRange(0, input.value.length);
  notify(document.execCommand("copy") ? done : "Tautannya sudah ditandai. Tahan lalu pilih Salin.");
}

/** Memuat ulang papan juara dan daftar teman. */
export async function loadPeople() {
  const r = await request("people");
  if (r.ok && r.people) set({ people: r.people });
}

// HP sering mematikan sambungan saat layar terkunci tanpa memberi tahu
// halaman, jadi sambungan diperiksa setiap kali halaman terlihat lagi.
function probe() {
  if (document.visibilityState !== "visible" || state.status === "replaced" || !state.profile || state.mustAccept) return;
  if (state.status === "online") request("ping");
  else connect();
}
document.addEventListener("visibilitychange", probe);
window.addEventListener("online", probe);
setInterval(probe, 20000);

class ApiError extends Error {
  constructor(
    message: string,
    readonly code?: string,
  ) {
    super(message);
  }
}

async function api<T>(method: string, path: string, body?: object): Promise<T> {
  const token = localStorage.getItem(TOKEN);
  let res: Response;
  try {
    res = await fetch(path, {
      method,
      headers: { "Content-Type": "application/json", ...(token && { Authorization: `Bearer ${token}` }) },
      body: body && JSON.stringify(body),
    });
  } catch {
    throw new Error("Server tidak terjangkau. Periksa internetmu.");
  }
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(data.message ?? "Server sedang bermasalah. Coba lagi.", data.code);
  return data;
}

/** Memuat ketentuan yang berlaku, lalu memeriksa apakah masih perlu disetujui. */
export async function loadTerms() {
  const terms = await api<TermsDoc>("GET", "/api/terms");
  const stale = localStorage.getItem(TERMS) !== terms.version;
  // Pemain yang sudah terdaftar diperiksa server saat menyambung.
  set({ terms, mustAccept: state.mustAccept || (!localStorage.getItem(TOKEN) && stale) });
}

export async function acceptTerms() {
  const { version } = state.terms!;
  if (localStorage.getItem(TOKEN)) {
    try {
      await api("POST", "/api/terms", { version });
    } catch (e) {
      if ((e as ApiError).code === "terms_required") await loadTerms(); // teksnya baru saja berganti
      throw e;
    }
  }
  localStorage.setItem(TERMS, version);
  set({ mustAccept: false });
  connect();
}

export async function saveProfile(p: Profile) {
  if (state.newAccount !== null) return claim(p);
  let saved: Profile;
  if (localStorage.getItem(TOKEN)) {
    saved = await api<Profile>("PUT", "/api/me", p);
  } else {
    const terms = localStorage.getItem(TERMS);
    const out = await api<{ token: string; player: Profile }>("POST", "/api/players", { ...p, terms }).catch(async (e) => {
      if (e.code === "terms_required") {
        localStorage.removeItem(TERMS);
        await loadTerms();
      }
      throw e;
    });
    localStorage.setItem(TOKEN, out.token);
    saved = out.player;
  }
  localStorage.setItem(PROFILE, JSON.stringify(saved));
  set({ profile: saved });
  if (!socket) connect();
}

/** Dipanggil sesaat sebelum pindah ke halaman Google. */
export const rememberPlace = () => sessionStorage.setItem(BACK, location.pathname);

export const cancelNewAccount = () => set({ newAccount: null });

/** Dipanggil sekali saat halaman dibuka. */
export async function start() {
  loadTerms().catch(() => {}); // layar ketentuan punya tombol coba lagi
  api<{ url: string }>("GET", "/api/google").then(
    ({ url }) => set({ googleURL: url }),
    () => {},
  );
  if (returned === "ok") {
    await claim().catch((e) => notify(e.message));
    set({ claiming: false });
  } else if (returned) {
    notify(returned === "batal" ? "Login Google dibatalkan." : "Login Google belum berhasil. Coba lagi.");
  }
  if (!socket) connect();
}

// claim membuka pemain milik akun Google yang baru saja dipastikan server.
// Akun baru di browser tanpa pemain perlu nama dulu.
async function claim(p?: Profile) {
  const out = await api<Claim>("POST", "/api/google/claim", { ...p, terms: localStorage.getItem(TERMS) ?? "" }).catch((e) => {
    if (e.code === "login_expired") set({ newAccount: null });
    throw e;
  });
  if (!out.token) return set({ newAccount: out.email });
  const guest = state.profile;
  if (out.kept_guest) localStorage.setItem(GUEST, JSON.stringify({ token: localStorage.getItem(TOKEN), profile: guest }));
  localStorage.setItem(PROFILE, JSON.stringify(out.player));
  localStorage.setItem(ACCOUNT, out.email);
  localStorage.setItem(TOKEN, out.token);
  set({ profile: out.player, account: out.email, newAccount: null, loaded: false, room: null, people: null });
  connect();
  if (out.kept_guest) notify(`Selamat datang kembali, ${out.player.name}. Data tamu di sini disimpan terpisah.`);
  else if (guest) notify("Akunmu tersambung. Kemenangan dan temanmu ikut ke akun ini.");
  else if (!p) notify(`Selamat datang kembali, ${out.player.name}.`);
}

export async function logout() {
  await api("POST", "/api/logout");
  forget();
}

// forget melepas pemain dari browser ini. Tamu yang disisihkan saat login
// muncul lagi.
function forget() {
  dropSocket();
  const guest = JSON.parse(localStorage.getItem(GUEST) ?? "null");
  [TOKEN, PROFILE, ACCOUNT, GUEST].forEach((k) => localStorage.removeItem(k));
  if (guest) {
    localStorage.setItem(PROFILE, JSON.stringify(guest.profile));
    localStorage.setItem(TOKEN, guest.token);
  }
  set({ profile: readProfile(), account: "", status: "connecting", loaded: false, room: null, people: null });
  loadTerms().catch(() => {});
  connect();
}

// Login atau keluar di tab lain berlaku di semua tab.
window.addEventListener("storage", (e) => e.key === TOKEN && location.reload());

/** Membuka atau menutup panduan. Pengenalan hanya muncul sendiri sekali. */
export function setGuide(guide: Guide) {
  if (state.guide === "intro") localStorage.setItem(SEEN, "1");
  set({ guide });
}

/** Melawan komputer tingkat mudah, setelah menanyakan nama kalau belum ada. */
export async function playEasy() {
  setGuide("");
  if (!state.profile || state.status !== "online") return set({ easyNext: true });
  set({ easyNext: false });
  const rules = (await loadPresets().catch(() => []))[0]?.config;
  await ask("practice", { level: "easy", bots: Math.min(3, (rules?.max_players ?? 4) - 1) });
}

export const loadLessons = () => api<Lesson[]>("GET", "/api/tutorial");
export const tryLesson = (lesson: string, move: { cards?: CardCode[]; declare?: boolean }) =>
  api<LessonVerdict>("POST", "/api/tutorial", { lesson, ...move });

let presets: Promise<Preset[]> | undefined;
export function loadPresets(): Promise<Preset[]> {
  presets ??= api<Preset[]>("GET", "/api/presets").catch((e) => {
    presets = undefined;
    throw e;
  });
  return presets;
}
