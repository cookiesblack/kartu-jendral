import { useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { Avatar, AVATARS, avatarName } from "./Avatar";
import { InstallButton, InstallNotice } from "./Install";
import { ListPage, PanelHead, type PageProps } from "./List";
import { Nav, Page } from "./Nav";
import { ask, enterRoom, notify, saveProfile, setGuide, useFresh, useNet } from "./net";
import { ActivePlayers } from "./People";
import { HowTo, JendralWarning, PACKS } from "./Rules";
import { LEVELS } from "./Table";
import { TermsText } from "./Terms";
import { ThemePicker, useTheme } from "./theme";
import { useRules } from "./Tutorial";
import { roomName, type Level, type Listing, type RulesConfig } from "./types";
import { BotMark, Dialog, LockIcon, NAME_MAX, PIN_MIN, PinInput, RobotIcon } from "./ui";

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

/** Beranda Teras Pantai. Yang Kain Merah ada di Classic.tsx. Gambarnya jadi latar di styles.css. */
export function Home() {
  const { go } = useContext(Nav);
  return (
    <Page className="front">
      <section className="hero">
        <h2>
          Main kartu Jendral, <span>sama teman atau sendiri.</span>
        </h2>
      </section>
      <PlayBox />

      <PublicRooms onAll={() => go("rooms")} />

      <ActivePlayers onAll={() => go("players")} />

      <div className="side">
        <section className="learn">
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M12 6.5C10 5 7 4.5 3.5 4.5V18c3.5 0 6.5.5 8.5 2 2-1.5 5-2 8.5-2V4.5C17 4.5 14 5 12 6.5ZM12 6.5V20" />
          </svg>
          <h2>Baru pertama kali?</h2>
          <p>Tutorial singkat dengan kartu</p>
          <button onClick={() => setGuide("tutorial")}>Mulai</button>
        </section>
        <section className="looks">
          <h2>Tampilan</h2>
          <ThemePicker />
        </section>
      </div>
      <InstallNotice />
    </Page>
  );
}

/** Pilihan lawan komputer dan tombol mulainya. Pilihannya tersimpan di pemanggilnya selama beranda terbuka. */
function useSoloOptions() {
  const { status } = useNet();
  const [bots, setBots] = useState(3);
  const [packs, setPacks] = useState(1);
  const [level, setLevel] = useState<Level>("medium");
  const [busy, setBusy] = useState(false);

  const rules = useRules((e) => notify(e.message));
  const minBots = Math.max(1, (rules?.min_players ?? 2) - 1);
  const maxBots = (rules?.max_players ?? 4) - 1;
  const rivals = Math.min(maxBots, Math.max(minBots, bots));
  const off = busy || status !== "online";
  const start = () => {
    setBusy(true);
    ask("practice", { level, bots: rivals, rules: { ...rules, packs } }).finally(() => setBusy(false));
  };

  return (
    <>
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
      <button disabled={off || !rules} onClick={start}>
        Mulai main
      </button>
    </>
  );
}

/** Di layar pendek, misalnya HP mendatar, pilihannya bisa terbuka di luar layar. */
function useInView(open: boolean) {
  const box = useRef<HTMLElement>(null);
  useEffect(() => {
    if (open) box.current?.scrollIntoView({ block: "nearest" });
  }, [open]);
  return box;
}

/** Lawan Komputer di Kain Merah. Pilihannya baru muncul setelah tombolnya ditekan. */
export function Solo() {
  const [solo, setSolo] = useState(false);
  const vs = useInView(solo);
  const options = useSoloOptions();
  return (
    <section className="vs" ref={vs}>
      <h2>
        <button aria-expanded={solo} aria-controls={solo ? "vs-options" : undefined} onClick={() => setSolo(!solo)}>
          <RobotIcon />
          <span>Lawan Komputer</span>
          <svg className="arrow" viewBox="0 0 24 24" aria-hidden="true">
            <path d="m6 9 6 6 6-6" />
          </svg>
        </button>
      </h2>
      {solo && (
        <div className="panel" id="vs-options">
          {options}
        </div>
      )}
    </section>
  );
}

/** Panel main di Teras Pantai: tombol tebal, atau hanya pilihan lawan komputer setelah tombolnya ditekan. */
function PlayBox() {
  const [solo, setSolo] = useState(false);
  const box = useInView(solo);
  const options = useSoloOptions();
  return (
    <section className="play-box" ref={box} aria-label="Mulai main">
      {solo ? (
        <div className="solo">
          <header>
            <button className="back-to" onClick={() => setSolo(false)} autoFocus>
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="M15 5l-7 7 7 7" />
              </svg>
              Kembali
            </button>
            <h2>Lawan Komputer</h2>
          </header>
          <div className="keys">{options}</div>
        </div>
      ) : (
        <RoomDoor>
          <button className="thick versus" onClick={() => setSolo(true)}>
            <RobotIcon />
            <span>
              Lawan Komputer
              <small>Main sendiri, langsung mulai</small>
            </span>
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="m9 5 7 7-7 7" />
            </svg>
          </button>
        </RoomDoor>
      )}
    </section>
  );
}

/** Membuat room baru, atau masuk memakai kode. Tanpa title: tombol tebal di beranda Teras Pantai, di atas children. */
export function RoomDoor({ title, children }: { title?: string; children?: ReactNode }) {
  const { profile, status } = useNet();
  const rules = useRules();
  const [code, setCode] = useState("");
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const off = busy || status !== "online";
  const wait = (work: Promise<unknown>) => {
    setBusy(true);
    work.finally(() => setBusy(false));
  };
  return (
    <>
      <section className="panel first">
        {title ? (
          <>
            <h2>{title}</h2>
            <button className="primary" disabled={off} onClick={() => setOpen(true)}>
              Buat room baru
            </button>
          </>
        ) : (
          <div className="big-buttons">
            <button className="thick invite-all" disabled={off} onClick={() => setOpen(true)}>
              <span className="heads" aria-hidden="true">
                <Avatar id="maleo" />
                <Avatar id="yaki" />
                <Avatar id="penyu" />
              </span>
              <span>
                Ajak teman main
                <small>Buat room, kirim tautannya</small>
              </span>
            </button>
            {children}
          </div>
        )}
        <form
          className="join"
          onSubmit={(e) => {
            e.preventDefault();
            wait(enterRoom(code));
          }}
        >
          {!title && <span aria-hidden="true">Punya kode?</span>}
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
      {open && <CreateRoom host={profile!.name} rules={rules} disabled={off} onCreate={(extra) => wait(ask("create", extra))} onClose={() => setOpen(false)} />}
    </>
  );
}

/** Aturan, tutorial, pemasangan, dan ketentuan. */
export function GuidePage() {
  const rules = useRules();
  const [open, setOpen] = useState(false);
  return (
    <Page title="Cara main">
      <section className="panel">{rules ? <HowTo rules={rules} /> : <p className="quiet left">Memuat aturan…</p>}</section>
      <section className="panel">
        <h2>Lainnya</h2>
        <InstallButton />
        <button onClick={() => setOpen(true)}>Ketentuan penggunaan</button>
      </section>
      {open && (
        <Dialog title="Ketentuan" onClose={() => setOpen(false)}>
          <TermsText />
        </Dialog>
      )}
    </Page>
  );
}

/** Daftar room publik, disegarkan selama beranda terbuka. */
export function PublicRooms({ onAll }: { onAll: () => void }) {
  const list = useFresh("list", 2500);
  return (
    <section className="panel">
      <PanelHead title="Room publik" onAll={onAll} />
      <RoomList rooms={list && (list.rooms ?? [])} />
    </section>
  );
}

/** Semua room publik, per halaman. */
export function RoomsPage({ page, onPage, onBack }: PageProps) {
  const list = useFresh("list", 2500, { page });
  return (
    <ListPage title="Room publik" menu="Room" page={page} reply={list} onPage={onPage} onBack={onBack} head={<RoomDoor title="Buat atau masuk room" />}>
      <RoomList rooms={list && (list.rooms ?? [])} />
    </ListPage>
  );
}

function RoomList({ rooms }: { rooms: Listing[] | null }) {
  const { status } = useNet();
  const theme = useTheme();
  const [busy, setBusy] = useState(false);
  const off = busy || status !== "online";
  const enter = (code: string, watch: boolean) => {
    setBusy(true);
    enterRoom(code, { watch }).finally(() => setBusy(false));
  };
  if (!rooms) return <p className="quiet left">Memuat daftar…</p>;
  if (rooms.length === 0) return <p className="quiet left">Belum ada room publik. Buat satu supaya orang lain bisa masuk.</p>;
  if (theme === "teras")
    return (
      <ul className="tables">
        {rooms.map((r) => (
          <RoomCard key={r.code} room={r} off={off} enter={enter} />
        ))}
      </ul>
    );
  return (
    <ul className="rooms">
      {rooms.map((r) => (
        <li key={r.code} className={r.can_join ? "" : "closed"}>
          {r.permanent ? <span className="always" aria-hidden="true">★</span> : <Avatar id={r.host.avatar} />}
          <span>
            <b>
              <span>{roomName(r.name, r.host.name)}</span>
              {r.locked && <LockIcon />}
              {r.computers && <BotMark />}
            </b>
            <small>
              {r.name && !r.permanent && `${r.host.name}, `}
              {r.permanent && r.players === 0 && "Selalu buka, "}
              {r.players} dari {r.max} pemain{r.packs > 1 && `, ${r.packs} pack kartu`}
              {r.can_watch && !r.can_join && `, ${r.state === "full" ? "penuh" : "sedang main"}`}
            </small>
          </span>
          {r.can_watch && (
            <button className={r.can_join ? "watch-it also" : "watch-it"} disabled={off} onClick={() => enter(r.code, true)} aria-label={`Tonton ${roomName(r.name, r.host.name)}`}>
              Tonton
            </button>
          )}
          {r.can_join ? (
            <button disabled={off} onClick={() => enter(r.code, false)} aria-label={`Masuk ${roomName(r.name, r.host.name)}`}>
              {r.state === "open" ? "Masuk" : "Kembali"}
            </button>
          ) : (
            !r.can_watch && <small>{r.state === "full" ? "Penuh" : "Sedang main"}</small>
          )}
        </li>
      ))}
    </ul>
  );
}

/** Kartu room di Teras Pantai: mejanya dari atas, dengan kursi yang terisi dan yang masih kosong. */
function RoomCard({ room: r, off, enter }: { room: Listing; off: boolean; enter: (code: string, watch: boolean) => void }) {
  const name = roomName(r.name, r.host.name);
  const far = Math.ceil(r.max / 2); // kursi di sisi atas meja
  const chairs = Array.from({ length: r.max }, (_, i) => (
    <i key={i} className={i < r.players ? "taken" : ""}>
      {i === 0 && r.players > 0 && !r.permanent && <Avatar id={r.host.avatar} />}
    </i>
  ));
  return (
    <li>
      <div className="seating" aria-hidden="true">
        <div>{chairs.slice(0, far)}</div>
        <span>
          <u />
          <u />
          <u />
        </span>
        <div>{chairs.slice(far)}</div>
      </div>
      <b>
        <span>{name}</span>
        {r.locked && <LockIcon />}
        {r.computers && <BotMark />}
      </b>
      <small>
        {r.players} dari {r.max}
        {r.can_join || !r.can_watch ? " pemain" : r.state === "full" ? ", penuh" : ", sedang main"}
        {r.packs > 1 && `, ${r.packs} pack`}
      </small>
      {r.name && !r.permanent && <small className="also">Dibuat {r.host.name}</small>}
      <div className="doors">
        {r.can_join && (
          <button disabled={off} onClick={() => enter(r.code, false)} aria-label={`Masuk ${name}`}>
            {r.state === "open" ? "Masuk" : "Kembali"}
          </button>
        )}
        {r.can_watch && (
          <button className={r.can_join ? "watch-it also" : "watch-it"} disabled={off} onClick={() => enter(r.code, true)} aria-label={`Tonton ${name}`}>
            Tonton
          </button>
        )}
        {!r.can_join && !r.can_watch && <button disabled>{r.state === "full" ? "Penuh" : "Sedang main"}</button>}
      </div>
    </li>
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
