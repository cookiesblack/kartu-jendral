import { useEffect, useState } from "react";
import { Wordmark } from "./App";
import { Avatar, AVATARS, avatarName } from "./Avatar";
import { ask, loadPresets, notify, saveProfile, useNet } from "./net";
import { HowToPlay } from "./Rules";
import type { Preset } from "./types";
import { Dialog, HelpButton, SoundToggle } from "./ui";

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
  const { profile, status } = useNet();
  const [presets, setPresets] = useState<Preset[]>([]);
  const [bots, setBots] = useState(3);
  const [code, setCode] = useState("");
  const [open, setOpen] = useState<"" | "profile" | "help">("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    loadPresets().then(setPresets, (e) => notify(e.message));
  }, []);

  const rules = presets[0]?.config;
  const minBots = Math.max(1, (rules?.min_players ?? 2) - 1);
  const maxBots = (rules?.max_players ?? 4) - 1;
  const run = (type: string, extra?: object) => {
    setBusy(true);
    ask(type, extra).finally(() => setBusy(false));
  };
  const off = busy || status !== "online";

  return (
    <main className="home">
      <nav>
        <button className="me" onClick={() => setOpen("profile")} aria-label="Ganti nama atau avatar">
          <Avatar id={profile!.avatar} />
          {profile!.name}
        </button>
        <span className="spacer" />
        <SoundToggle />
        <HelpButton onClick={() => setOpen("help")} />
      </nav>
      <Wordmark />

      <section className="panel">
        <h2>Main bersama teman</h2>
        <button className="primary" disabled={off} onClick={() => run("create")}>
          Buat room
        </button>
        <form
          className="join"
          onSubmit={(e) => {
            e.preventDefault();
            run("join", { code });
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

      <section className="panel">
        <h2>Latihan lawan bot</h2>
        <div className="choices wide" role="radiogroup" aria-label="Jumlah bot">
          {Array.from({ length: maxBots - minBots + 1 }, (_, i) => i + minBots).map((n) => (
            <button key={n} role="radio" aria-checked={bots === n} onClick={() => setBots(n)}>
              {n} bot
            </button>
          ))}
        </div>
        <button disabled={off} onClick={() => run("practice", { bots: Math.min(maxBots, Math.max(minBots, bots)) })}>
          Mulai latihan
        </button>
      </section>

      {open === "profile" && (
        <Dialog title="Profil" onClose={() => setOpen("")}>
          <ProfileForm submit="Simpan" onDone={() => setOpen("")} />
        </Dialog>
      )}
      {open === "help" && rules && <HowToPlay rules={rules} onClose={() => setOpen("")} />}
    </main>
  );
}
