import { useEffect, useState } from "react";
import { Avatar } from "./Avatar";
import { ask, loadPresets, notify } from "./net";
import { FriendButton } from "./People";
import { HowToPlay, JendralWarning, RulesForm } from "./Rules";
import type { Preset, Room, RulesConfig } from "./types";
import { Dialog, HelpButton, SoundToggle } from "./ui";

export function Lobby({ room }: { room: Room }) {
  const [presets, setPresets] = useState<Preset[]>([]);
  const [open, setOpen] = useState<"" | "rules" | "help">("");
  const host = room.you === room.host;
  const { rules, seats } = room;
  const free = Math.max(0, rules.max_players - seats.length);
  const missing = rules.min_players - seats.length;

  useEffect(() => {
    loadPresets().then(setPresets, () => {});
  }, []);

  // Batas pemain dan jumlah pack dipilih sendiri per room, jadi tidak dihitung
  // sebagai beda aturan.
  const essence = (r: RulesConfig) => JSON.stringify({ ...r, max_players: 0, packs: 1 });
  const preset = presets.find((p) => essence(p.config) === essence(rules));

  async function share() {
    const url = `${location.origin}/r/${room.code}`;
    try {
      if (navigator.share) await navigator.share({ title: "Jendral", text: `Main Jendral, kode room ${room.code}`, url });
      else {
        await navigator.clipboard.writeText(url);
        notify("Tautan disalin.");
      }
    } catch (e) {
      if ((e as Error).name !== "AbortError") notify(`Bagikan tautan ini: ${url}`);
    }
  }

  return (
    <main className="lobby">
      <nav>
        <button className="link" onClick={() => ask("leave")}>
          Keluar
        </button>
        <span className="spacer" />
        <SoundToggle />
        <HelpButton onClick={() => setOpen("help")} />
      </nav>

      {room.mode !== "practice" ? (
        <header className="invite">
          <p>{room.mode === "public" ? "Room publik, kode" : "Room privat, kode"}</p>
          <strong>{room.code}</strong>
          <button onClick={share}>Bagikan undangan</button>
        </header>
      ) : (
        <header className="invite">
          <strong className="words">Vs Komputer</strong>
        </header>
      )}

      <section className="panel">
        <h2>
          Pemain {seats.length}/{rules.max_players}
        </h2>
        <ul className="seats">
          {seats.map((s, i) => (
            <li key={s.id} className={s.connected ? "" : "offline"}>
              <Avatar id={s.avatar} />
              <span>
                <b>{s.name}</b>
                <small>
                  {[i === room.you && "Kamu", i === room.host && "Pembuat room", s.bot && "Komputer", !s.connected && "Terputus"]
                    .filter(Boolean)
                    .join(", ") || "Siap"}
                </small>
              </span>
              {s.code && i !== room.you && <FriendButton person={{ code: s.code, name: s.name, avatar: s.avatar }} />}
              {host && i !== room.you && (
                <button className="link" onClick={() => ask("kick", { seat: s.id })} aria-label={`Keluarkan ${s.name}`}>
                  Keluarkan
                </button>
              )}
            </li>
          ))}
          {free > 0 && host && (
            <li className="empty">
              <button onClick={() => ask("add_bot")}>Tambah komputer</button>
            </li>
          )}
        </ul>
      </section>

      <section className="panel">
        <h2>Aturan</h2>
        <p>
          {preset ? (
            <>
              <b>{preset.name}.</b> {preset.description}
            </>
          ) : (
            <b>Aturan sendiri</b>
          )}
        </p>
        <p>Memakai {rules.packs} pack kartu.</p>
        {host && <JendralWarning rules={rules} />}
        <button onClick={() => setOpen(host ? "rules" : "help")}>{host ? "Ubah aturan" : "Lihat aturan"}</button>
      </section>

      <div className="dock">
        {host ? (
          <button className="primary" disabled={missing > 0} onClick={() => ask("start")}>
            {missing > 0 ? `Butuh ${missing} pemain lagi` : "Mulai main"}
          </button>
        ) : (
          <p>Menunggu {seats[room.host]?.name} memulai</p>
        )}
      </div>

      {open === "help" && <HowToPlay rules={rules} onClose={() => setOpen("")} />}
      {open === "rules" && (
        <Dialog
          title="Aturan"
          onClose={() => setOpen("")}
          footer={
            <button className="primary" onClick={() => setOpen("")}>
              Selesai
            </button>
          }
        >
          <div className="choices wide" role="radiogroup" aria-label="Paket aturan">
            {presets.map((p) => (
              <button key={p.slug} role="radio" aria-checked={p === preset} onClick={() => ask("rules", { rules: { ...p.config, max_players: rules.max_players, packs: rules.packs } })}>
                {p.name}
              </button>
            ))}
          </div>
          <RulesForm value={rules} onChange={(r) => ask("rules", { rules: r })} />
        </Dialog>
      )}
    </main>
  );
}
