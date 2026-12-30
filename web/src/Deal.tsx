import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from "react";
import { sounds } from "./sound";
import type { Match } from "./types";

// Animasi pembuka: kartu dikocok di tengah meja, lalu dibagikan satu per satu.
// Kartunya sudah diacak dan dibagi server, jadi ini hanya pertunjukan. Semua
// kartu terbang tertutup, dan gerak kocokannya diacak ulang setiap kali.

const SHUFFLE = 1900; // ms
const FLIGHT = 320;
const REST = 150;

export interface DealPlan {
  start: number; // performance.now()
  first: number;
  players: number;
  total: number;
  gap: number; // jarak antarkartu
}

/** Lama seluruhnya paling banyak 5 detik, server menunggu sampai 7 detik. */
export function planDeal(match: Match): DealPlan {
  const total = match.counts.reduce((a, b) => a + b, 0);
  return { start: performance.now(), first: match.deal?.first ?? 0, players: match.counts.length, total, gap: Math.min(45, 2600 / total) };
}

/** Jumlah kartu pertama yang sudah lepas dari dek sejak ms. */
const gone = (p: DealPlan, ms: number) => Math.max(0, Math.min(p.total, Math.floor((ms - SHUFFLE) / p.gap) + 1));

/** Sisa kartu lawan selama pembagian, bertambah setiap kartunya mendarat. */
export function Arriving({ plan, seat }: { plan: DealPlan; seat: number }) {
  const [, tick] = useState(0);
  useEffect(() => {
    const t = setInterval(() => tick((n) => n + 1), 60);
    return () => clearInterval(t);
  }, []);
  const landed = gone(plan, performance.now() - plan.start - FLIGHT);
  const turn = (seat - plan.first + plan.players) % plan.players; // urutan kursi ini dalam satu keliling
  return <>{Math.floor((landed + plan.players - 1 - turn) / plan.players)}</>;
}

const rand = (reach: number) => (Math.random() * 2 - 1) * reach;
const at = (x: number, y: number, turn: number, scale = 1) => `translate(${x}px, ${y}px) rotate(${turn}deg) scale(${scale})`;

function scramble<T>(list: T[]): T[] {
  const out = [...list];
  for (let i = out.length - 1; i > 0; i--) {
    const j = Math.floor(Math.random() * (i + 1));
    [out[i], out[j]] = [out[j], out[i]];
  }
  return out;
}

export function Deal({ plan, you, onDone }: { plan: DealPlan; you: number; onDone: () => void }) {
  const box = useRef<HTMLButtonElement>(null);
  const done = useRef(onDone);
  done.current = onDone;
  const [dealing, setDealing] = useState(false);

  useLayoutEffect(() => {
    if (document.hidden || matchMedia("(prefers-reduced-motion: reduce)").matches) return done.current();
    const table = box.current!.closest(".table")!;
    const middle = (el: Element) => {
      const r = el.getBoundingClientRect();
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    };
    const pile = middle(table.querySelector(".pile")!);
    const rings = [...table.querySelectorAll(".opponents .ring")].map(middle);
    // Urutan mendarat di tangan sendiri diacak, supaya tidak membocorkan apa pun
    // dan terlihat seperti kartu yang belum disusun.
    const slots = scramble([...table.querySelectorAll(".mine .slot .card")].map((el, i) => ({ ...middle(el), i })));
    const reachX = Math.min(innerWidth * 0.4, 260);
    const reachY = Math.min(innerHeight * 0.17, 130);
    const total = SHUFFLE + plan.total * plan.gap + FLIGHT + REST;

    const backs = [...box.current!.querySelectorAll<HTMLElement>(".back")];
    backs.forEach((el, i) => {
      const seat = (plan.first + i) % plan.players;
      const mine = seat === you;
      const slot = mine ? slots.pop() : undefined;
      const to = slot ?? rings[(seat - you - 1 + plan.players) % plan.players] ?? pile;
      el.style.left = `${pile.x}px`;
      el.style.top = `${pile.y}px`;
      el.style.zIndex = String(slot ? plan.total + slot.i : plan.total - i);

      const stack = -i * 0.12;
      const rest = at(0, stack, 0);
      const side = Math.random() < 0.5 ? -1 : 1;
      const mess = () => at(rand(reachX), rand(reachY), rand(260));
      const leave = SHUFFLE + i * plan.gap;
      const frames: [number, string, number?, string?][] = [
        [0, rest],
        [SHUFFLE * 0.17, mess()], // diaduk di meja
        [SHUFFLE * 0.33, mess()],
        [SHUFFLE * 0.49, mess()],
        [SHUFFLE * 0.64, rest], // dirapikan
        [SHUFFLE * 0.76, at(side * (54 + rand(6)), stack + rand(5), side * (8 + rand(5)))], // dibelah dua
        [SHUFFLE * 0.92, rest], // disatukan lagi
        [leave, rest, 1, "cubic-bezier(.2,.7,.3,1)"],
        [leave + FLIGHT, at(to.x - pile.x, to.y - pile.y, slot ? 0 : rand(40), slot ? 1 : 0.5)],
      ];
      if (!slot) frames.push([leave + FLIGHT + 90, at(to.x - pile.x, to.y - pile.y, 0, 0.4), 0]);
      const last = frames.at(-1)!;
      frames.push([total, last[1], last[2]]);
      el.animate(
        frames.map(([t, transform, opacity = 1, easing = "ease-in-out"]) => ({ offset: Math.min(1, t / total), transform, opacity, easing })),
        { duration: total, fill: "both" },
      );
    });

    let heard = 0;
    const riffles = [0, SHUFFLE * 0.33, SHUFFLE * 0.74];
    const sound = setInterval(() => {
      const ms = performance.now() - plan.start;
      if (riffles.length && ms >= riffles[0]) {
        riffles.shift();
        sounds.shuffle();
      }
      const n = gone(plan, ms);
      if (n > heard) sounds.deal();
      heard = n;
    }, 70);
    const t1 = setTimeout(() => setDealing(true), SHUFFLE);
    const t2 = setTimeout(() => done.current(), total);
    return () => {
      clearInterval(sound);
      clearTimeout(t1);
      clearTimeout(t2);
      backs.forEach((el) => el.getAnimations().forEach((a) => a.cancel()));
    };
  }, []);

  // Ketukan ganda di tombol Mulai jangan sampai ikut melewati animasinya.
  const skip = () => performance.now() - plan.start > 400 && onDone();
  return (
    <button className="deal" ref={box} onClick={skip} aria-label="Kartu sedang dikocok dan dibagikan. Ketuk untuk lewati.">
      {Array.from({ length: plan.total }, (_, i) => (
        <span className="back" key={i} />
      ))}
      <span className="note" style={{ "--z": plan.total * 2 } as CSSProperties}>
        <b>{dealing ? "Membagikan kartu…" : "Mengocok kartu…"}</b>
        <small>Ketuk untuk lewati</small>
      </span>
    </button>
  );
}
