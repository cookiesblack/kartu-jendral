import type { CSSProperties } from "react";
import type { CardCode, Kind } from "./types";

// Gambar J, Q, K dan bentuk jenis kartu karya Adrian Kennard, CC0.
// Lihat kartu/SUMBER.md.
const art = import.meta.glob<string>("./kartu/*.svg", { eager: true, query: "?url", import: "default" });
const artOf = (c: CardCode) => art[`./kartu/${c}.svg`];

/** Ambil gambar lebih dulu, supaya kartu pertama tidak muncul kosong. */
export function preloadCards() {
  for (const url of Object.values(art)) new Image().src = url;
}

const PIPS: Record<string, { path: string; name: string; red: boolean }> = {
  C: { name: "keriting", red: false, path: "M30 150C35 385 85 400 130 500L-130 500C-85 400 -35 385 -30 150A10 10 0 0 0 -50 150A210 210 0 1 1 -124 -51A10 10 0 0 0 -110 -65A230 230 0 1 1 110 -65A10 10 0 0 0 124 -51A210 210 0 1 1 50 150A10 10 0 0 0 30 150Z" },
  D: { name: "wajik", red: true, path: "M-400 0C-350 0 0 -450 0 -500C0 -450 350 0 400 0C350 0 0 450 0 500C0 450 -350 0 -400 0Z" },
  H: { name: "hati", red: true, path: "M0 -300C0 -400 100 -500 200 -500C300 -500 400 -400 400 -250C400 0 0 400 0 500C0 400 -400 0 -400 -250C-400 -400 -300 -500 -200 -500C-100 -500 0 -400 -0 -300Z" },
  S: { name: "sekop", red: false, path: "M0 -500C100 -250 355 -100 355 185A150 150 0 0 1 55 185A10 10 0 0 0 35 185C35 385 85 400 130 500L-130 500C-85 400 -35 385 -35 185A10 10 0 0 0 -55 185A150 150 0 0 1 -355 185C-355 -100 -100 -250 0 -500Z" },
};

export const isJoker = (c: CardCode) => c[0] === "J" && (c[1] === "B" || c[1] === "R");
export const rankText = (c: CardCode) => (isJoker(c) ? "JOKER" : c[0] === "T" ? "10" : c[0]);

export function cardName(c: CardCode): string {
  if (c === "JR") return "Joker merah";
  if (c === "JB") return "Joker hitam";
  return `${rankText(c)} ${PIPS[c[1]].name}`;
}

function Pip({ suit }: { suit: string }) {
  return (
    <svg className="pip" viewBox="-500 -540 1000 1080" aria-hidden="true">
      <path d={PIPS[suit].path} fill="currentColor" />
    </svg>
  );
}

// Letak gambar jenis pada kartu angka seperti kartu remi biasa: [kolom, baris].
// Separuh bawah digambar terbalik.
const sides = (...rows: number[]) => rows.flatMap((y) => [[-1, y], [1, y]]);
const LAYOUT: Record<string, number[][]> = {
  A: [[0, 0]],
  "2": [[0, -1], [0, 1]],
  "3": [[0, -1], [0, 0], [0, 1]],
  "4": sides(-1, 1),
  "5": [...sides(-1, 1), [0, 0]],
  "6": sides(-1, 0, 1),
  "7": [...sides(-1, 0, 1), [0, -0.5]],
  "8": [...sides(-1, 0, 1), [0, -0.5], [0, 0.5]],
  "9": [...sides(-1, -1 / 3, 1 / 3, 1), [0, 0]],
  "10": [...sides(-1, -1 / 3, 1 / 3, 1), [0, -2 / 3], [0, 2 / 3]],
};

function Pips({ rank, suit }: { rank: string; suit: string }) {
  const size = rank === "A" ? 0.13 : 0.058;
  return (
    <svg className="face" viewBox="-83 -131 166 262" aria-hidden="true">
      {LAYOUT[rank].map(([x, y]) => (
        <path key={`${x},${y}`} d={PIPS[suit].path} fill="currentColor" transform={`translate(${x * 45} ${y * 99}) scale(${size}) rotate(${y > 0 ? 180 : 0})`} />
      ))}
    </svg>
  );
}

export function Card({ code, className = "", style }: { code: CardCode; className?: string; style?: CSSProperties }) {
  const joker = isJoker(code);
  const rank = rankText(code);
  const index = joker ? (
    [..."JOKER"].map((l, i) => <i key={i}>{l}</i>)
  ) : (
    <>
      <b>{rank}</b>
      <Pip suit={code[1]} />
    </>
  );
  const red = joker ? code === "JR" : PIPS[code[1]].red;
  return (
    <span className={`card ${red ? "red" : ""} ${joker ? "joker" : ""} ${className}`} style={style}>
      <span className="index">{index}</span>
      {artOf(code) ? <img className="face" src={artOf(code)} alt="" draggable={false} /> : <Pips rank={rank} suit={code[1]} />}
      <span className="index end" aria-hidden="true">
        {index}
      </span>
    </span>
  );
}

/** Memberi nama unik per lembar, karena dengan beberapa pack kartunya bisa kembar. */
export function copies(codes: CardCode[]): { id: string; code: CardCode }[] {
  const seen: Record<string, number> = {};
  return codes.map((code) => ({ code, id: `${code}.${(seen[code] = (seen[code] ?? 0) + 1)}` }));
}

/** Simbol yang masih kurang dari empat kartu sama di tangan, atau null kalau tidak ada yang nyaris. */
export function almostFour(hand: CardCode[]): string | null {
  const groups = new Map<string, string>();
  for (const c of hand) if (!isJoker(c)) groups.set(c[0], (groups.get(c[0]) ?? "") + c[1]);
  for (const [rank, suits] of groups) {
    const missing = [...SUITS].filter((s) => !suits.includes(s));
    if (suits.length >= 4 && missing.length) return `${rankText(rank + "C")} belum Jendral, kurang ${missing.map((s) => SIGNS[s]).join(" ")}`;
  }
  return null;
}

export function comboName(kind: Kind, size: number): string {
  return {
    single: "Satuan",
    pair: "Pasangan",
    triple: "Tiga sama",
    full: "Tiga sama + pasangan",
    run: `Seri ${size} kartu`,
    four: "KARTU JENDRAL",
  }[kind];
}

const RANKS = "3456789TJQKA2";
const SUITS = "CDHS";
export const SIGNS: Record<string, string> = { C: "♣", D: "♦", H: "♥", S: "♠" };

const strength = (c: CardCode) => (isJoker(c) ? (c === "JR" ? 14 : 13) : RANKS.indexOf(c[0]));

export function sortHand(hand: CardCode[], bySuit: boolean): CardCode[] {
  const suit = (c: CardCode) => (isJoker(c) ? 4 : SUITS.indexOf(c[1]));
  return [...hand].sort((a, b) =>
    bySuit ? suit(a) - suit(b) || strength(a) - strength(b) : strength(a) - strength(b) || suit(a) - suit(b),
  );
}
