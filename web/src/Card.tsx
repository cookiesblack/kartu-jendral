import type { CSSProperties } from "react";
import type { CardCode, Kind } from "./types";

const PIPS: Record<string, { path: string; name: string; red: boolean }> = {
  C: {
    name: "keriting",
    red: false,
    path: "M12 2.6a4.4 4.4 0 0 0-3.7 6.8 4.4 4.4 0 1 0 2.6 7.3c-.2 2-.9 3.5-2.4 4.7h7c-1.5-1.2-2.2-2.7-2.4-4.7a4.4 4.4 0 1 0 2.6-7.3A4.4 4.4 0 0 0 12 2.6z",
  },
  D: { name: "wajik", red: true, path: "M12 1.8c2 3.9 4.4 7.2 7.6 10.2-3.2 3-5.6 6.3-7.6 10.2-2-3.9-4.4-7.2-7.6-10.2C7.6 9 10 5.7 12 1.8z" },
  H: {
    name: "hati",
    red: true,
    path: "M12 21.4C7.5 17.8 3 13.9 3 8.9 3 5.7 5.3 3.3 8.1 3.3c1.7 0 3.1.9 3.9 2.3.8-1.4 2.2-2.3 3.9-2.3C18.7 3.3 21 5.7 21 8.9c0 5-4.5 8.9-9 12.5z",
  },
  S: {
    name: "sekop",
    red: false,
    path: "M12 2.2c4 3.9 8.7 7 8.7 11.3a4.3 4.3 0 0 1-7.5 2.9c.2 2.1.9 3.7 2.4 5H8.4c1.5-1.3 2.2-2.9 2.4-5a4.3 4.3 0 0 1-7.5-2.9C3.3 9.2 8 6.1 12 2.2z",
  },
};

const STAR = "M12 1.8l3 6.5 7.1.8-5.3 4.8 1.5 7L12 17.3l-6.3 3.6 1.5-7L1.9 9.1 9 8.3z";

export const isJoker = (c: CardCode) => c[0] === "J" && (c[1] === "B" || c[1] === "R");
export const rankText = (c: CardCode) => (isJoker(c) ? "JOKER" : c[0] === "T" ? "10" : c[0]);

export function cardName(c: CardCode): string {
  if (c === "JR") return "Joker merah";
  if (c === "JB") return "Joker hitam";
  return `${rankText(c)} ${PIPS[c[1]].name}`;
}

export function Pip({ suit }: { suit: string }) {
  return (
    <svg className="pip" viewBox="0 0 24 24" aria-hidden="true">
      <path d={PIPS[suit].path} fill="currentColor" />
    </svg>
  );
}

function Star() {
  return (
    <svg className="pip" viewBox="0 0 24 24" aria-hidden="true">
      <path d={STAR} fill="currentColor" />
    </svg>
  );
}

// Kartu tinggi memakai tanda pangkat, jadi urutan kekuatannya terbaca sendiri:
// J, Q, K bertakik satu sampai tiga, A berbintang satu, 2 berbintang dua.
function Insignia({ rank }: { rank: string }) {
  const chevrons = { J: 1, Q: 2, K: 3 }[rank];
  if (chevrons) {
    return (
      <svg className="insignia" viewBox="0 0 24 24" aria-hidden="true">
        {Array.from({ length: chevrons }, (_, i) => {
          const y = 12 - (chevrons - 1) * 2.9 + i * 5.8;
          return <path key={i} d={`M4 ${y - 2.2}l8 4.6 8-4.6`} fill="none" stroke="currentColor" strokeWidth="2.9" />;
        })}
      </svg>
    );
  }
  return (
    <span className="insignia stars">
      <Star />
      {rank === "2" && <Star />}
    </span>
  );
}

export function Card({ code, className = "", style }: { code: CardCode; className?: string; style?: CSSProperties }) {
  if (isJoker(code)) {
    return (
      <span className={`card joker ${code === "JR" ? "red" : ""} ${className}`} style={style}>
        <span className="index">
          {"JOKER".split("").map((l, i) => (
            <i key={i}>{l}</i>
          ))}
        </span>
        <span className="face">
          <Star />
        </span>
      </span>
    );
  }
  const rank = rankText(code);
  return (
    <span className={`card ${PIPS[code[1]].red ? "red" : ""} ${className}`} style={style}>
      <span className="index">
        <b>{rank}</b>
        <Pip suit={code[1]} />
      </span>
      <span className="face">{"JQKA2".includes(rank) ? <Insignia rank={rank} /> : <Pip suit={code[1]} />}</span>
    </span>
  );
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

const strength = (c: CardCode) => (isJoker(c) ? (c === "JR" ? 14 : 13) : RANKS.indexOf(c[0]));

export function sortHand(hand: CardCode[], bySuit: boolean): CardCode[] {
  const suit = (c: CardCode) => (isJoker(c) ? 4 : SUITS.indexOf(c[1]));
  return [...hand].sort((a, b) =>
    bySuit ? suit(a) - suit(b) || strength(a) - strength(b) : strength(a) - strength(b) || suit(a) - suit(b),
  );
}
