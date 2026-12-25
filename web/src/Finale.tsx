import { useEffect, type CSSProperties } from "react";
import { Card } from "./Card";
import { soundOn, sounds } from "./sound";
import type { Match, Room } from "./types";

const COLORS = ["#f0b43c", "#fbf4e4", "#c8323a", "#4f8a6b", "#7f92dd"];

// Angka semu-acak yang tetap, supaya serpihan tidak meloncat saat dirender ulang.
const spread = (i: number, salt: number) => {
  const x = Math.sin(i * 127.1 + salt * 311.7) * 43758.5453;
  return x - Math.floor(x);
};

const SHOW_MS = 3800;

/** Notifikasi akhir permainan. Setiap pemain melihat versinya sendiri. */
export function Finale({ room, match, onDone }: { room: Room; match: Match; onDone: () => void }) {
  const { ranks, reason } = match.result!;
  const winner = ranks.indexOf(1);
  const name = room.seats[winner].name;
  const jendral = reason === "four_kind";
  const won = winner === room.you;
  const placed = !won && !jendral && room.rules.end_mode === "rank_all" && ranks[room.you] < Math.max(...ranks);

  const view = jendral
    ? won
      ? { mood: "win jendral", title: "JENDRAL!", text: "Kamu mengeluarkan KARTU JENDRAL. Semua lawan kalah.", sound: sounds.jendral }
      : { mood: "lose jendral", title: "KENA JENDRAL!", text: `${name} mengeluarkan KARTU JENDRAL. Semua yang lain kalah.`, sound: sounds.kenaJendral }
    : won
      ? { mood: "win", title: "MENANG!", text: "Kartumu habis lebih dulu.", sound: sounds.win }
      : placed
        ? { mood: "placed", title: `PERINGKAT ${ranks[room.you]}`, text: `${name} menang.`, sound: sounds.turn }
        : { mood: "lose", title: "KALAH!", text: `${name} menang. Kartumu sisa ${match.counts[room.you]}.`, sound: sounds.lose };

  useEffect(() => {
    view.sound();
    if (soundOn()) navigator.vibrate?.(jendral ? [80, 40, 80, 40, 260] : won ? [60, 40, 160] : 200);
    const t = setTimeout(onDone, SHOW_MS);
    return () => clearTimeout(t);
  }, []);

  const party = view.mood.startsWith("win");
  const pieces = party ? (jendral ? 64 : 46) : view.mood === "placed" ? 0 : 14;
  const cards = match.table.at(-1)?.combo?.cards ?? [];
  return (
    <button className={`finale ${view.mood}`} onClick={onDone} aria-label={`${view.title} ${view.text} Ketuk untuk lanjut.`}>
      {party && <span className="rays" />}
      {jendral && <span className="shock" />}
      <span className="pieces" aria-hidden="true">
        {Array.from({ length: pieces }, (_, i) => {
          const angle = spread(i, 1) * Math.PI * 2;
          const reach = 22 + spread(i, 2) * 46;
          return (
            <i
              key={i}
              className={jendral && party && i % 3 === 0 ? "star" : ""}
              style={
                {
                  "--x": `${spread(i, 3) * 100}vw`,
                  "--dx": `${Math.cos(angle) * reach}vmax`,
                  "--dy": `${Math.sin(angle) * reach}vmax`,
                  "--turn": `${Math.round(spread(i, 4) * 1080 - 540)}deg`,
                  "--wait": `${(spread(i, 5) * (party ? 0.9 : 1.6)).toFixed(2)}s`,
                  "--time": `${(1.7 + spread(i, 6) * 1.3).toFixed(2)}s`,
                  "--color": COLORS[i % COLORS.length],
                } as CSSProperties
              }
            />
          );
        })}
      </span>
      <span className="center">
        {jendral && (
          <span className="four">
            {cards.map((c, i) => (
              <span key={i} style={{ "--i": i - 1.5 } as CSSProperties}>
                <Card code={c} />
              </span>
            ))}
          </span>
        )}
        <strong>{view.title}</strong>
        <span className="text">{view.text}</span>
      </span>
      <small>Ketuk untuk lanjut</small>
    </button>
  );
}
