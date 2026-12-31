// Bentuk data dari server. Lihat internal/room/view.go dan internal/rules.

export type CardCode = string; // "3C", "TH", "2S", "JB", "JR"

export interface RulesConfig {
  min_players: number;
  max_players: number;
  packs: number;
  jokers: number;
  jokers_each: boolean;
  joker_color: boolean;
  joker_order: "red_high" | "equal";
  joker_beats: "single" | "any";
  max_hand: number;
  opening_card: CardCode;
  opening_must_play: boolean;
  opening_tie: "first_dealt" | "most";
  next_starter: "opening_card" | "winner" | "loser";
  single_suit: boolean;
  suits_matter: boolean;
  suit_order: string;
  allow_pairs: boolean;
  allow_triples: boolean;
  allow_full: boolean;
  allow_runs: boolean;
  run_min: number;
  run_with_two: boolean;
  run_longer_beats: boolean;
  run_one_suit: boolean;
  run_same_suit: boolean;
  flush_run_higher: boolean;
  pass_rule: "free" | "stuck";
  pass_locks: boolean;
  four_kind: "declare" | "instant" | "bomb" | "off";
  four_when: "anytime" | "lead" | "vs_single" | "vs_joker";
  four_suits: boolean;
  joker_answers: boolean;
  draw_leftover: boolean;
  show_score: boolean;
  watchable: boolean;
  end_mode: "first_out" | "rank_all";
  turn_seconds: number;
}

export interface Preset {
  slug: string;
  name: string;
  description: string;
  config: RulesConfig;
}

export type Kind = "single" | "pair" | "triple" | "full" | "run" | "four";

export interface GameEvent {
  seq: number;
  kind: "play" | "pass" | "declare" | "draw" | "clear";
  seat: number;
  combo?: { kind: Kind; cards: CardCode[] };
}

export interface Seat {
  id: number;
  code?: string; // kode pemain, tidak ada untuk komputer
  name: string;
  avatar: string;
  bot: boolean;
  connected: boolean;
  left: boolean;
  wants_next: boolean;
  late_in_ms?: number; // sisa waktu menekan Siap di room permanen, kalau yang lain sudah menunggu
  score?: number; // jumlah menang di room ini, tidak ada kalau disembunyikan atau kursinya diganti komputer
}

/** Kursi dengan skor tertinggi, bisa lebih dari satu. */
export const leads = (seats: Seat[], s: Seat) => !!s.score && seats.every((x) => (x.score ?? 0) <= s.score!);

export interface Match {
  no: number;
  seq: number;
  turn: number;
  time_left_ms: number;
  counts: number[];
  passed: boolean[];
  places: number[]; // peringkat yang sudah habis kartunya, 0 kalau masih bermain
  table: GameEvent[];
  recent: GameEvent[];
  mine: {
    hand: CardCode[];
    playable: CardCode[];
    opening?: CardCode;
    can_pass: boolean;
    can_declare: boolean;
    can_draw?: boolean;
  };
  pile?: number; // kartu sisa yang masih bisa ditarik
  answering?: boolean; // pemilik giliran bisa membalas KARTU JENDRAL dengan Joker
  paused?: boolean; // server baru menyala, menunggu pemain lain tersambung
  started_by?: "opening_card" | "lowest_card" | "winner" | "loser"; // hanya sebelum langkah pertama
  deal?: { first: number; watch: boolean }; // kartu masih dibagikan, giliran belum mulai
  vote?: { id: number; by: number; agreed: boolean[]; time_left_ms: number }; // usulan kocok ulang, permainan berhenti
  result?: { reason: "empty_hand" | "four_kind"; ranks: number[] };
}

/** Nama room yang ditampilkan. */
export const roomName = (name: string | undefined, host: string | undefined) => name || `Room ${host ?? ""}`.trim();

/** Pemberitahuan untuk room yang computers-nya menyala. */
export const COMPUTERS_HERE = "Sebagian pemain di room ini komputer.";

export type Level = "easy" | "medium" | "hard";

export interface Room {
  code: string;
  name?: string; // tanpa nama memakai nama pembuatnya, lihat roomName
  mode: "private" | "public" | "practice";
  level?: Level;
  status: "lobby" | "playing" | "finished";
  rules: RulesConfig;
  locked: boolean; // memakai PIN
  pin?: string; // hanya dikirim ke pembuat room
  you: number; // -1 untuk penonton
  watching?: boolean; // ini kiriman untuk penonton
  watchers?: number; // jumlah penonton
  permanent?: boolean; // tanpa pemilik, mulai setelah semua menekan Siap
  computers?: boolean; // sebagian pemainnya komputer yang tidak ditandai, wajib ditulis di layar
  start_in_ms?: number; // hitungan mundur sebelum mulai
  host: number;
  seats: Seat[];
  match?: Match;
}

export interface Listing {
  code: string;
  name?: string;
  host: Profile;
  players: number;
  max: number;
  packs: number;
  state: "open" | "full" | "playing";
  can_join: boolean;
  can_watch: boolean;
  locked: boolean; // PIN akan diminta
  permanent?: boolean; // selalu ada, tanpa pemilik
  computers?: boolean; // sama seperti di Room
}

export interface Reply {
  id: number;
  ok: boolean;
  code?: string;
  message?: string;
  kind?: Kind;
  cards?: CardCode[];
  declare?: boolean;
  rooms?: Listing[];
  people?: People;
  active?: Active;
}

export interface Person extends Profile {
  code: string;
  status?: "offline" | "online" | "busy";
}

/** Pemain yang bisa diajak duel sekarang, urutannya acak. */
export interface Active {
  players: Person[];
  more: boolean;
  computers?: boolean; // sebagian isinya komputer yang tidak ditandai
}

export interface People {
  member: boolean; // false untuk tamu, yang hanya bisa melihat papan juara
  code: string; // kode sendiri
  top: (Person & { wins: number; matches: number })[];
  friends: Person[];
  requests: Person[]; // menunggu konfirmasiku
  sent: Person[]; // menunggu konfirmasi mereka
}

export interface DuelOffer {
  id: number;
  with: Person;
  left_ms: number;
}

export interface Duels {
  incoming: DuelOffer[];
  outgoing: DuelOffer | null;
}

export interface Lesson {
  id: string;
  title: string;
  text: string;
  note?: string;
  done: string;
  table?: { kind: Kind; cards: CardCode[] };
  hand: CardCode[];
  playable: CardCode[];
  opening?: CardCode;
  can_pass: boolean;
  can_declare: boolean;
  solution: { cards?: CardCode[] };
}

export interface LessonVerdict {
  ok: boolean;
  done: boolean;
  kind?: Kind;
  message?: string;
}

export interface TermsDoc {
  version: string;
  text: string;
}

export interface Profile {
  name: string;
  avatar: string;
}

/** Jawaban sesudah login Google. Tanpa token berarti akunnya belum punya nama. */
export interface Claim {
  email: string;
  token?: string;
  player: Profile;
  kept_guest?: boolean;
}

/** Hasil satu kursi di akhir permainan. by adalah yang mengeluarkan KARTU JENDRAL. */
export function standing(match: Match, rules: RulesConfig, seat: number) {
  const { ranks, reason } = match.result!;
  const jendral = reason === "four_kind";
  const last = ranks[seat] === Math.max(...ranks);
  return {
    rank: ranks[seat],
    won: ranks[seat] === 1,
    lost: last && (jendral || rules.end_mode === "rank_all"),
    by: jendral ? match.table.at(-1)!.seat : -1,
  };
}
