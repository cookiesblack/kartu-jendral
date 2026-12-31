import { useEffect, useRef, useState } from "react";
import { Wordmark } from "./App";
import { Avatar, AVATARS, avatarName } from "./Avatar";
import { Account } from "./Google";
import { InstallNotice } from "./Install";
import { ask, enterRoom, loadPresets, notify, request, saveProfile, useNet } from "./net";
import { ActivePlayers, PeopleButtons } from "./People";
import { HowToPlay, JendralWarning, PACKS } from "./Rules";
import { LEVELS } from "./Table";
import { TermsText } from "./Terms";
import { COMPUTERS_HERE, roomName, type Level, type Listing, type Preset, type RulesConfig } from "./types";
import { Dialog, HelpButton, LockIcon, NAME_MAX, PIN_MIN, PinInput, SoundToggle } from "./ui";

export function ProfileForm({ submit, onDone }: { submit: string; onDone?: () => void }) {
  const { profile } = useNet();
  const [name, setName] = useState(profile?.name ?? "");
  const [avatar, setAvatar] = useState(profile?.avatar ?? AVATARS[0]);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  async function save(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true);
    try {
      await saveProfile({ name, avatar });
      onDone?.();
    } catch (err) {
      setError((err as Error).message);
      setBusy(false);
    }
  }

  return (
    <form className="profile" onSubmit={save}>
      <label>
        Nama
        <input value={name} onChange={(e) => setName(e.target.value)} maxLength={16} autoComplete="nickname" required minLength={2} />
      </label>
      <div className="avatars" role="radiogroup" aria-label="Avatar">
        {AVATARS.map((a) => (
          <button type="button" key={a} role="radio" aria-checked={a === avatar} aria-label={avatarName(a)} onClick={() => setAvatar(a)}>
            <Avatar id={a} />
          </button>
        ))}
      </div>
      {error && (
        <p className="error" role="alert">
          {error}
        </p>
      )}
      <button className="primary" disabled={busy || name.trim().length < 2}>
        {submit}
      </button>
    </form>
  );
}

export function Home() {
  const { profile, status, people, googleURL } = useNet();
  const [presets, setPresets] = useState<Preset[]>([]);
  const [bots, setBots] = useState(3);
  const [packs, setPacks] = useState(1);
  const [level, setLevel] = useState<Level>("medium");
  const [code, setCode] = useState("");
  const [open, setOpen] = useState<"" | "profile" | "help" | "create" | "terms">("");
  const [busy, setBusy] = useState(false);
  const [solo, setSolo] = useState(false);
  const vs = useRef<HTMLElement>(null);

  // Di layar pendek, misalnya HP mendatar, pilihannya bisa terbuka di luar layar.
  useEffect(() => {
    if (solo) vs.current?.scrollIntoView({ block: "nearest" });
  }, [solo]);

  useEffect(() => {
    loadPresets().then(setPresets, (e) => notify(e.message));
  }, []);

  const rules = presets[0]?.config;
  const minBots = Math.max(1, (rules?.min_players ?? 2) - 1);
  const maxBots = (rules?.max_players ?? 4) - 1;
  const rivals = Math.min(maxBots, Math.max(minBots, bots));
  const run = (type: string, extra?: object) => {
    setBusy(true);
    ask(type, extra).finally(() => setBusy(false));
  };
  const enter = (code: string, watch = false) => {
    setBusy(true);
    enterRoom(code, { watch }).finally(() => setBusy(false));
  };
  const off = busy || status !== "online";

  return (
    <main className="home">
      <nav>
        <button className="me" onClick={() => setOpen("profile")} aria-label="Ganti nama atau avatar">
          <Avatar id={profile!.avatar} />
          <span>{profile!.name}</span>
        </button>
        <span className="spacer" />
        {googleURL && people && !people.member && (
          <button className="link" onClick={() => setOpen("profile")}>
            Login
          </button>
        )}
        <SoundToggle />
        <HelpButton onClick={() => setOpen("help")} />
      </nav>
      <Wordmark />
      <section className="vs" ref={vs}>
        <h2>
          <button aria-expanded={solo} aria-controls={solo ? "vs-options" : undefined} onClick={() => setSolo(!solo)}>
            <svg className="robot" viewBox="0 0 24 24" aria-hidden="true">
              <path d="M12 7V3.5M2.5 13v3M21.5 13v3M9 16.5h6" />
              <rect x="5" y="7" width="14" height="13" rx="3.5" />
              <path d="M9 12v.5M15 12v.5" />
            </svg>
            <span>Lawan Komputer</span>
            <svg className="arrow" viewBox="0 0 24 24" aria-hidden="true">
              <path d="m6 9 6 6 6-6" />
            </svg>
          </button>
        </h2>
        {solo && (
          <div className="panel" id="vs-options">
            <div className="pick" role="radiogroup" aria-label="Tingkat">
              <span>Tingkat</span>
              <div className="choices wide">
                {(Object.keys(LEVELS) as Level[]).map((l) => (
                  <button key={l} role="radio" aria-checked={level === l} onClick={() => setLevel(l)}>
                    {LEVELS[l]}
                  </button>
                ))}
              </div>
            </div>
            <div className="pick" role="radiogroup" aria-label="Jumlah lawan">
              <span>Lawan</span>
              <div className="choices wide">
                {Array.from({ length: maxBots - minBots + 1 }, (_, i) => i + minBots).map((n) => (
                  <button key={n} role="radio" aria-checked={rivals === n} onClick={() => setBots(n)}>
                    {n}
                  </button>
                ))}
              </div>
            </div>
            <div className="pick" role="radiogroup" aria-label="Jumlah pack kartu lawan komputer">
              <span>Pack kartu</span>
              <div className="choices wide">
                {PACKS.map((n) => (
                  <button key={n} role="radio" aria-checked={packs === n} onClick={() => setPacks(n)}>
                    {n}
                  </button>
                ))}
              </div>
            </div>
            {rules && <JendralWarning rules={{ ...rules, packs, max_players: rivals + 1 }} />}
            <button disabled={off || !rules} onClick={() => run("practice", { level, bots: rivals, rules: { ...rules, packs } })}>
              Mulai main
            </button>
          </div>
        )}
      </section>

      <section className="panel first">
        <h2>Main bersama teman</h2>
        <button className="primary" disabled={off} onClick={() => setOpen("create")}>
          Buat room baru
        </button>
        <form
          className="join"
          onSubmit={(e) => {
            e.preventDefault();
            enter(code);
          }}
        >
          <input
            value={code}
            onChange={(e) => setCode(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 5))}
            placeholder="Kode room"
            aria-label="Kode room"
            autoCapitalize="characters"
            autoComplete="off"
            spellCheck={false}
          />
          <button disabled={off || code.length !== 5}>Masuk</button>
        </form>
      </section>

      <PublicRooms disabled={off} onJoin={enter} />

      <ActivePlayers />

      <PeopleButtons />

      <button className="link" onClick={() => setOpen("terms")}>
        Ketentuan penggunaan
      </button>
      <InstallNotice />

      {open === "terms" && (
        <Dialog title="Ketentuan" onClose={() => setOpen("")}>
          <TermsText />
        </Dialog>
      )}
      {open === "profile" && (
        <Dialog title="Profil" onClose={() => setOpen("")}>
          <Account onDone={() => setOpen("")} />
          <ProfileForm submit="Simpan" onDone={() => setOpen("")} />
        </Dialog>
      )}
      {open === "create" && <CreateRoom host={profile!.name} rules={rules} disabled={off} onCreate={(extra) => run("create", extra)} onClose={() => setOpen("")} />}
      {open === "help" && rules && <HowToPlay rules={rules} onClose={() => setOpen("")} />}
    </main>
  );
}

/** Daftar room publik, disegarkan selama beranda terbuka. */
function PublicRooms({ disabled, onJoin }: { disabled: boolean; onJoin: (code: string, watch: boolean) => void }) {
  const { status } = useNet();
  const [rooms, setRooms] = useState<Listing[] | null>(null);

  useEffect(() => {
    if (status !== "online") return;
    let live = true;
    const load = async () => {
      if (document.visibilityState !== "visible") return;
      const r = await request("list");
      if (live && r.ok) setRooms(r.rooms ?? []);
    };
    load();
    const t = setInterval(load, 2500);
    return () => {
      live = false;
      clearInterval(t);
    };
  }, [status]);

  return (
    <section className="panel">
      <h2>Room publik</h2>
      {!rooms ? (
        <p className="quiet left">Memuat daftar…</p>
      ) : rooms.length === 0 ? (
        <p className="quiet left">Belum ada room publik. Buat satu supaya orang lain bisa masuk.</p>
      ) : (
        <ul className="rooms">
          {rooms.map((r) => (
            <li key={r.code} className={r.can_join ? "" : "closed"}>
              {r.permanent ? <span className="always" aria-hidden="true">★</span> : <Avatar id={r.host.avatar} />}
              <span>
                <b>
                  <span>{roomName(r.name, r.host.name)}</span>
                  {r.locked && <LockIcon />}
                </b>
                <small>
                  {r.name && !r.permanent && `${r.host.name}, `}
                  {r.permanent && r.players === 0 && "Selalu buka, "}
                  {r.players} dari {r.max} pemain{r.packs > 1 && `, ${r.packs} pack kartu`}
                  {r.can_watch && !r.can_join && `, ${r.state === "full" ? "penuh" : "sedang main"}`}
                </small>
                {r.computers && <small>{COMPUTERS_HERE}</small>}
              </span>
              {r.can_watch && (
                <button disabled={disabled} onClick={() => onJoin(r.code, true)} aria-label={`Tonton ${roomName(r.name, r.host.name)}`}>
                  Tonton
                </button>
              )}
              {r.can_join ? (
                <button disabled={disabled} onClick={() => onJoin(r.code, false)} aria-label={`Masuk ${roomName(r.name, r.host.name)}`}>
                  {r.state === "open" ? "Masuk" : "Kembali"}
                </button>
              ) : (
                !r.can_watch && <small>{r.state === "full" ? "Penuh" : "Sedang main"}</small>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function CreateRoom({
  host,
  rules,
  disabled,
  onCreate,
  onClose,
}: {
  host: string;
  rules?: RulesConfig;
  disabled: boolean;
  onCreate: (extra: object) => void;
  onClose: () => void;
}) {
  const [open, setOpen] = useState(false);
  const [max, setMax] = useState(rules?.max_players ?? 4);
  const [packs, setPacks] = useState(rules?.packs ?? 1);
  const [watch, setWatch] = useState(rules?.watchable ?? true);
  const [name, setName] = useState("");
  const [pin, setPin] = useState("");
  const min = rules?.min_players ?? 2;
  return (
    <Dialog
      title="Buat room"
      onClose={onClose}
      footer={
        <button className="primary" disabled={disabled || (pin.length > 0 && pin.length < PIN_MIN)} onClick={() => onCreate({ rules: rules && { ...rules, packs, watchable: watch }, name, ...(pin && { pin }), ...(open && { public: true, max_players: max }) })}>
          {open ? "Buat room publik" : "Buat room privat"}
        </button>
      }
    >
      <label className="field">
        <span>Nama room, boleh dikosongkan</span>
        <input value={name} onChange={(e) => setName(e.target.value)} maxLength={NAME_MAX} placeholder={roomName("", host)} autoComplete="off" />
      </label>
      <div className="kinds" role="radiogroup" aria-label="Jenis room">
        <button role="radio" aria-checked={!open} onClick={() => setOpen(false)}>
          <b>Privat</b>
          <span>Hanya yang punya tautan atau kode bisa masuk.</span>
        </button>
        <button role="radio" aria-checked={open} onClick={() => setOpen(true)}>
          <b>Publik</b>
          <span>Muncul di daftar, siapa pun bisa masuk{pin && " asal tahu PIN-nya"}.</span>
        </button>
      </div>
      {open && (
        <div className="field" role="radiogroup" aria-label="Pemain paling banyak">
          <span>Pemain paling banyak</span>
          <div className="choices wide">
            {Array.from({ length: 6 - min + 1 }, (_, i) => i + min).map((n) => (
              <button key={n} role="radio" aria-checked={max === n} onClick={() => setMax(n)}>
                {n}
              </button>
            ))}
          </div>
        </div>
      )}
      {open && (
        <div className="field" role="radiogroup" aria-label="Boleh ditonton orang lain">
          <span>Boleh ditonton orang lain</span>
          <div className="choices wide">
            {[true, false].map((yes) => (
              <button key={String(yes)} role="radio" aria-checked={watch === yes} onClick={() => setWatch(yes)}>
                {yes ? "Boleh" : "Tidak"}
              </button>
            ))}
          </div>
        </div>
      )}
      <div className="field" role="radiogroup" aria-label="Jumlah pack kartu">
        <span>Jumlah pack kartu</span>
        <div className="choices wide">
          {PACKS.map((n) => (
            <button key={n} role="radio" aria-checked={packs === n} onClick={() => setPacks(n)}>
              {n}
            </button>
          ))}
        </div>
      </div>
      <label className="field">
        <span>PIN, boleh dikosongkan</span>
        <PinInput value={pin} onChange={setPin} />
      </label>
      {rules && <JendralWarning rules={{ ...rules, packs, max_players: open ? max : rules.max_players }} />}
    </Dialog>
  );
}
