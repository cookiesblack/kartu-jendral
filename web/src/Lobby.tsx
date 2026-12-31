import { useEffect, useRef, useState } from "react";
import { Avatar } from "./Avatar";
import { ask, copyFrom, loadPresets, notify } from "./net";
import { FriendButton } from "./People";
import { sounds } from "./sound";
import { useTimeLeft } from "./Table";
import { HowToPlay, JendralWarning, RulesForm } from "./Rules";
import { COMPUTERS_HERE, roomName, type Preset, type Room, type RulesConfig } from "./types";
import { Dialog, HelpButton, LockIcon, NAME_MAX, PIN_MIN, PinInput, Score, SoundToggle } from "./ui";

export function Lobby({ room, receivedAt }: { room: Room; receivedAt: number }) {
  const [presets, setPresets] = useState<Preset[]>([]);
  const [open, setOpen] = useState<"" | "rules" | "help">("");
  const host = room.you === room.host;
  const { rules, seats } = room;
  const free = Math.max(0, rules.max_players - seats.length);
  const missing = rules.min_players - seats.length;

  useEffect(() => {
    loadPresets().then(setPresets, () => {});
  }, []);

  // Batas pemain, jumlah pack, tampilan skor, dan penonton dipilih sendiri per room, jadi tidak dihitung
  // sebagai beda aturan.
  const essence = (r: RulesConfig) => JSON.stringify({ ...r, max_players: 0, packs: 1, show_score: true, watchable: false });
  const preset = presets.find((p) => essence(p.config) === essence(rules));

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
          <RoomName name={room.name ?? ""} host={seats[room.host]?.name} edit={host} />
          <p>{room.mode === "public" ? "Room publik, kode" : "Room privat, kode"}</p>
          <strong>{room.code}</strong>
          <InviteLink code={room.code} name={roomName(room.name, seats[room.host]?.name)} />
          {host ? <RoomPin pin={room.pin ?? ""} /> : room.locked && <p className="locked"><LockIcon /> Room ini memakai PIN.</p>}
        </header>
      ) : (
        <header className="invite">
          <strong className="words">Lawan Komputer</strong>
        </header>
      )}

      <section className="panel">
        <h2>
          Pemain {seats.length}/{rules.max_players}
        </h2>
        {room.computers && <p className="quiet left">{COMPUTERS_HERE}</p>}
        <ul className="seats">
          {seats.map((s, i) => (
            <li key={s.id} className={s.connected ? "" : "offline"}>
              <Avatar id={s.avatar} />
              <span>
                <b>{s.name}</b>
                <small>
                  {[i === room.you && "Kamu", i === room.host && "Pembuat room", s.bot && "Komputer", !s.connected && "Terputus", room.permanent && s.connected && (s.wants_next ? "Siap" : "Belum siap")]
                    .filter(Boolean)
                    .join(", ") || "Siap"}
                </small>
              </span>
              {seats.some((x) => x.score) && <Score seats={seats} seat={s} />}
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
        {room.mode === "public" && rules.watchable && <p>Room ini boleh ditonton{room.watchers ? `, dan ada ${room.watchers} penonton` : ""}.</p>}
        {host && <JendralWarning rules={rules} />}
        <button onClick={() => setOpen(host ? "rules" : "help")}>{host ? "Ubah aturan" : "Lihat aturan"}</button>
      </section>

      <div className="dock">
        {room.permanent ? (
          <Ready room={room} receivedAt={receivedAt} />
        ) : host ? (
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
              <button key={p.slug} role="radio" aria-checked={p === preset} onClick={() => ask("rules", { rules: { ...p.config, max_players: rules.max_players, packs: rules.packs, show_score: rules.show_score, watchable: rules.watchable } })}>
                {p.name}
              </button>
            ))}
          </div>
          <RulesForm open={room.mode === "public"} value={rules} onChange={(r) => ask("rules", { rules: r })} />
        </Dialog>
      )}
    </main>
  );
}

/** Tombol Siap di room permanen, yang mulai sendiri begitu semua siap. */
function Ready({ room, receivedAt }: { room: Room; receivedAt: number }) {
  const me = room.seats[room.you];
  const [busy, setBusy] = useState(false);
  const late = !!me.late_in_ms;
  useEffect(() => {
    if (!late) return;
    sounds.turn();
    navigator.vibrate?.([60, 40, 60]);
  }, [late]);
  return (
    <>
      <ReadyNote room={room} receivedAt={receivedAt} />
      <button
        className={me.wants_next ? "" : "primary"}
        disabled={busy}
        onClick={() => {
          setBusy(true);
          ask("ready", { accept: !me.wants_next }).finally(() => setBusy(false));
        }}
      >
        {me.wants_next ? "Batal siap" : "Siap"}
      </button>
    </>
  );
}

/** Apa yang ditunggu room permanen, untuk pemain dan penonton. */
export function ReadyNote({ room, receivedAt }: { room: Room; receivedAt: number }) {
  const { seats, rules } = room;
  const me = seats[room.you];
  const start = useTimeLeft({ time_left_ms: room.start_in_ms ?? 0 }, receivedAt);
  const late = useTimeLeft({ time_left_ms: me?.late_in_ms ?? 0 }, receivedAt);
  const missing = rules.min_players - seats.length;
  const waiting = seats.filter((s) => !s.wants_next && s !== me).map((s) => s.name);
  if (start !== null) {
    return (
      <p role="status">
        Semua siap. Mulai dalam <b>{Math.max(1, Math.ceil(start / 1000))}</b>
      </p>
    );
  }
  if (late !== null) return <p>Yang lain sudah siap. Tekan Siap dalam {Math.ceil(late / 1000)} detik, atau kamu jadi penonton.</p>;
  return (
    <p role="status">
      {missing > 0
        ? `Butuh ${missing} pemain lagi. Permainan mulai setelah semua siap.`
        : !me && room.computers
          ? "Permainan mulai setelah semua siap."
          : me && !me.wants_next
            ? "Tekan Siap. Permainan mulai setelah semua siap."
            : `Menunggu ${waiting.join(", ")} menekan Siap.`}
    </p>
  );
}

/** Tautan yang membawa siapa pun langsung ke room ini. */
function InviteLink({ code, name }: { code: string; name: string }) {
  const input = useRef<HTMLInputElement>(null);
  const url = `${location.origin}/r/${code}`;
  const text = `Main Jendral yuk di "${name}"! Buka tautan ini untuk masuk:`;

  async function share() {
    try {
      await navigator.share({ title: "Jendral", text, url });
    } catch (e) {
      if ((e as Error).name !== "AbortError") notify("Belum bisa dibagikan. Salin saja tautannya.");
    }
  }

  return (
    <>
      <input ref={input} className="url" readOnly value={url} aria-label="Tautan room" onFocus={(e) => e.target.select()} />
      <div className="ways">
        <button onClick={() => copyFrom(input.current!, "Tautan disalin.")}>Salin tautan</button>
        <a className="button" href={`https://wa.me/?text=${encodeURIComponent(`${text} ${url}`)}`} target="_blank" rel="noopener noreferrer">
          Kirim ke WhatsApp
        </a>
        {"share" in navigator && <button onClick={share}>Bagikan</button>}
      </div>
    </>
  );
}

/** Nama room, bisa diubah oleh pembuatnya selama di lobi. */
function RoomName({ name, host, edit }: { name: string; host?: string; edit: boolean }) {
  const [draft, setDraft] = useState<string | null>(null); // null berarti tidak sedang diubah

  if (draft !== null) {
    return (
      <form
        className="join naming"
        onSubmit={async (e) => {
          e.preventDefault();
          if (await ask("name", { name: draft })) setDraft(null);
        }}
      >
        <input value={draft} onChange={(e) => setDraft(e.target.value)} maxLength={NAME_MAX} placeholder={roomName("", host)} aria-label="Nama room" autoComplete="off" autoFocus />
        <button className="primary">Simpan</button>
        <button type="button" className="link" onClick={() => setDraft(null)}>
          Batal
        </button>
      </form>
    );
  }
  return (
    <h1 className="room-name">
      <bdi>{roomName(name, host)}</bdi>
      {edit && (
        <button className="link" onClick={() => setDraft(name)}>
          Ganti nama
        </button>
      )}
    </h1>
  );
}

/** PIN room, hanya terlihat dan bisa diubah oleh pembuat room. */
function RoomPin({ pin }: { pin: string }) {
  const [draft, setDraft] = useState<string | null>(null); // null berarti tidak sedang diubah

  if (draft !== null) {
    return (
      <form
        className="join"
        onSubmit={async (e) => {
          e.preventDefault();
          if (await ask("pin", { pin: draft })) setDraft(null);
        }}
      >
        <PinInput value={draft} onChange={setDraft} autoFocus />
        <button className="primary" disabled={draft.length < PIN_MIN}>
          Simpan
        </button>
        <button type="button" className="link" onClick={() => setDraft(null)}>
          Batal
        </button>
      </form>
    );
  }
  if (!pin) {
    return (
      <button className="link" onClick={() => setDraft("")}>
        Pasang PIN
      </button>
    );
  }
  return (
    <>
      <p className="locked">
        <LockIcon /> PIN <b>{pin}</b>
        <button className="link" onClick={() => setDraft(pin)}>
          Ubah
        </button>
        <button className="link" onClick={() => ask("pin", { pin: "" })}>
          Hapus
        </button>
      </p>
      <p>Tautannya tidak memuat PIN, jadi kirim juga PIN-nya.</p>
    </>
  );
}
