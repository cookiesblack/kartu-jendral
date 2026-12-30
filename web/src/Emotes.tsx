import { useEffect, useRef, useState, type CSSProperties } from "react";
import { onEmote, request } from "./net";
import type { Room } from "./types";
import { Dialog } from "./ui";

// Emotikon ala siaran langsung: diketuk, lalu melayang di sisi kanan meja.

const POPULAR = ["😂", "❤️", "👍", "😮", "😭"];
const IDEAS = ["🎉", "🔥", "😎", "😡", "🤔", "🤣", "😍", "🥳", "😴", "🙏", "👏", "💪", "😱", "🤯", "🙈", "👻", "💀", "🤡", "🐢", "🐒", "🍀", "☕", "🌶️", "⭐"];
const OWN = "jendral.emot"; // emoji pilihan pemain, hanya di browser ini

const PICTURE = "\\p{Extended_Pictographic}\\uFE0F?\\p{Emoji_Modifier}?";
const ONE_EMOJI = new RegExp(`^(?:\\p{RI}\\p{RI}|[0-9#*]\\uFE0F?\\u20E3|${PICTURE}(?:\\u200D${PICTURE}){0,3})$`, "u");

const LIFE_MS = 2800; // sama dengan animasi .float
const MOST = 24; // yang melayang bersamaan
const GAP_MS = 90; // jeda ketukan, supaya sambungan tidak dianggap membanjiri server

/** Baris emotikon yang menggantikan isi bar atas selama terbuka. */
export function EmoteBar({ onClose }: { onClose: () => void }) {
  const [own, setOwn] = useState(() => localStorage.getItem(OWN) ?? "");
  const [picking, setPicking] = useState(false);
  const last = useRef(0);
  const send = (emoji: string) => {
    const now = performance.now();
    if (now - last.current < GAP_MS) return;
    last.current = now;
    request("emote", { emoji }); // yang melewati batas server cukup tidak muncul
  };
  const pick = (emoji: string) => {
    localStorage.setItem(OWN, emoji);
    setOwn(emoji);
    setPicking(false);
    last.current = 0; // pilihan baru selalu ikut terkirim
    send(emoji);
  };
  return (
    <>
      <div className="emotes" role="toolbar" aria-label="Emotikon">
        {POPULAR.map((e) => (
          <button key={e} onClick={() => send(e)} aria-label={`Kirim ${e}`}>
            {e}
          </button>
        ))}
        <button className="own" onClick={() => (own ? send(own) : setPicking(true))} aria-label={own ? `Kirim ${own}, pilihanmu` : "Pilih emoji sendiri"}>
          {own || "+"}
        </button>
        {own && (
          <button className="link" onClick={() => setPicking(true)}>
            Ganti
          </button>
        )}
        <button className="link" onClick={onClose}>
          Tutup
        </button>
      </div>
      {picking && <Picker onPick={pick} onClose={() => setPicking(false)} />}
    </>
  );
}

function Picker({ onPick, onClose }: { onPick: (emoji: string) => void; onClose: () => void }) {
  const [typed, setTyped] = useState("");
  const emoji = typed.trim();
  const good = ONE_EMOJI.test(emoji);
  return (
    <Dialog title="Emoji pilihanmu" onClose={onClose}>
      <div className="ideas">
        {IDEAS.map((e) => (
          <button key={e} onClick={() => onPick(e)} aria-label={`Pakai ${e}`}>
            {e}
          </button>
        ))}
      </div>
      <form
        className="join"
        onSubmit={(e) => {
          e.preventDefault();
          if (good) onPick(emoji);
        }}
      >
        <input value={typed} onChange={(e) => setTyped(e.target.value)} placeholder="Atau ketik satu emoji" aria-label="Emoji sendiri" autoComplete="off" />
        <button className="primary" disabled={!good}>
          Pakai
        </button>
      </form>
      {emoji && !good && <p className="error">Isi dengan satu emoji saja.</p>}
    </Dialog>
  );
}

interface Floating {
  key: number;
  emoji: string;
  name: string;
  x: number;
  sway: number;
}

let count = 0;

/** Emotikon yang sedang melayang. Tidak pernah menerima ketukan. */
export function Floats({ room }: { room: Room }) {
  const [list, setList] = useState<Floating[]>([]);
  const seats = useRef(room.seats);
  seats.current = room.seats;
  const you = room.seats[room.you]?.id;
  useEffect(() => {
    const timers = new Set<ReturnType<typeof setTimeout>>();
    const stop = onEmote(({ seat, emoji }) => {
      const from = seats.current.find((s) => s.id === seat);
      if (!from || document.hidden) return; // tab tertutup tidak menumpuk animasi
      const one = { key: ++count, emoji, name: seat === you ? "Kamu" : from.name, x: Math.random() * 40, sway: Math.random() * 28 - 14 };
      setList((l) => [...l.slice(1 - MOST), one]);
      const t = setTimeout(() => {
        timers.delete(t);
        setList((l) => l.filter((f) => f !== one));
      }, LIFE_MS);
      timers.add(t);
    });
    return () => {
      stop();
      timers.forEach(clearTimeout);
    };
  }, [you]);
  return (
    <div className="floats" aria-hidden="true">
      {list.map((f) => (
        <span className="float" key={f.key} style={{ "--x": `${f.x}px`, "--sway": `${f.sway}px` } as CSSProperties}>
          {f.emoji}
          <small>{f.name}</small>
        </span>
      ))}
    </div>
  );
}
