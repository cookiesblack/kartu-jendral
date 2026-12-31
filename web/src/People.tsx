import { useEffect, useState } from "react";
import { Avatar } from "./Avatar";
import { LoginPrompt } from "./Google";
import { ListPage, PanelHead, type PageProps } from "./List";
import { Page, PeopleTabs } from "./Nav";
import { ask, loadPeople, notify, useFresh, useNet } from "./net";
import { sounds } from "./sound";
import { useTheme } from "./theme";
import type { DuelOffer, People, Person } from "./types";
import { Dialog } from "./ui";

/** Papan juara dan teman di beranda Kain Merah. */
export function PeopleButtons({ start = "", onClose }: { start?: "" | "top" | "friends"; onClose: () => void }) {
  const { people } = useNet();
  const [open, setOpen] = useState(start);
  const close = () => (setOpen(""), onClose());
  const waiting = people?.requests.length ?? 0;
  return (
    <div className="people-buttons">
      <button onClick={() => setOpen("top")}>Papan juara</button>
      <button onClick={() => setOpen("friends")}>
        Teman
        {waiting > 0 && (
          <span className="badge" aria-label={`${waiting} permintaan`}>
            {waiting}
          </span>
        )}
      </button>
      {open === "top" && (
        <Dialog title="Papan juara" onClose={close}>
          <Champions />
        </Dialog>
      )}
      {open === "friends" && (
        <Dialog title="Teman" onClose={close}>
          <Friends />
        </Dialog>
      )}
    </div>
  );
}

const ACTIVE_STEP = 5;

/** Seed baru setiap kali daftarnya dibuka, supaya urutan acaknya tidak berubah saat disegarkan. */
const useSeed = () => useState(() => Math.floor(Math.random() * 2 ** 32))[0];

/** Pemain yang bisa diajak duel, disegarkan selama beranda terbuka. */
export function ActivePlayers({ onAll }: { onAll: () => void }) {
  const { status } = useNet();
  const row = useTheme() === "teras";
  const seed = useSeed();
  const [limit, setLimit] = useState(ACTIVE_STEP);
  const active = useFresh("active", 4000, { seed, limit })?.active;
  return (
    <section className="panel">
      <PanelHead title="Pemain aktif" onAll={onAll} />
      {/* {active?.computers && <p className="quiet left">Sebagian pemain di daftar ini komputer.</p>} */}
      <PlayerList players={active?.players} row={row} />
      {active?.more && (
        <button disabled={status !== "online" || active.players.length < limit} onClick={() => setLimit(limit + ACTIVE_STEP)}>
          Muat lagi
        </button>
      )}
    </section>
  );
}

/** Semua pemain yang bisa diajak duel, per halaman. */
export function PlayersPage({ page, onPage, onBack }: PageProps) {
  const seed = useSeed();
  const reply = useFresh("active", 4000, { seed, page });
  return (
    <ListPage title="Pemain aktif" menu="Pemain" page={page} reply={reply} onPage={onPage} onBack={onBack} head={<PeopleTabs />}>
      <PlayerList players={reply?.active?.players} />
    </ListPage>
  );
}

/** row: berjajar sebagai avatar, di beranda Teras Pantai. */
function PlayerList({ players, row }: { players?: Person[]; row?: boolean }) {
  const { status, people, googleURL } = useNet();
  const [login, setLogin] = useState<Person | null>(null); // yang ingin ditantang tamu
  // Kode hanya perlu dilihat kalau ada nama yang sama.
  const twin = (p: Person) => players!.filter((x) => x.name.toLowerCase() === p.name.toLowerCase()).length > 1;
  return (
    <>
      {!players ? (
        <p className="quiet left">Memuat daftar…</p>
      ) : players.length === 0 ? (
        <p className="quiet left">Belum ada pemain lain yang siap duel.{googleURL && " Yang tampil di sini pemain yang sudah login Google."}</p>
      ) : (
        <ul className={row ? "faces" : "people"}>
          {players.map((p) => (
            <li key={p.code}>
              <Avatar id={p.avatar} />
              <span className="who">
                <b>{p.name}</b>
                {(!row || twin(p)) && <small>{twin(p) ? p.code : "Siap duel"}</small>}
              </span>
              {people && !people.member ? (
                <button onClick={() => setLogin(p)} aria-label={`Ajak ${p.name} duel`}>
                  {row ? "Duel" : "Ajak duel"}
                </button>
              ) : (
                <button disabled={status !== "online"} onClick={() => ask("challenge", { player: p.code })} aria-label={`Ajak ${p.name} duel`}>
                  {row ? "Duel" : "Ajak duel"}
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
      {login && (
        <Dialog title="Ajak duel" onClose={() => setLogin(null)}>
          <LoginPrompt text={`Masuk dengan Google dulu untuk mengajak ${login.name} duel.`} />
        </Dialog>
      )}
    </>
  );
}

/** Daftar disegarkan selama lembarnya terbuka, supaya keadaan online-nya benar. */
function useFreshPeople(): People | null {
  const { people } = useNet();
  useEffect(() => {
    loadPeople();
    const t = setInterval(() => document.visibilityState === "visible" && loadPeople(), 4000);
    return () => clearInterval(t);
  }, []);
  return people;
}

/** Papan juara, menu Juara di Teras Pantai. */
export function TopPage() {
  return (
    <Page title="Papan juara">
      <section className="panel">
        <Champions />
      </section>
    </Page>
  );
}

/** Isi papan juara, dalam halaman atau lembar. */
function Champions() {
  const people = useFreshPeople();
  // Kode hanya perlu dilihat kalau ada nama yang sama.
  const twin = (p: Person) => people!.top.filter((x) => x.name.toLowerCase() === p.name.toLowerCase()).length > 1;
  return (
    <>
      <p>10 pemain yang paling sering menang lawan orang lain. Menang lawan komputer saja tidak dihitung.</p>
      {!people ? (
        <p className="quiet left">Memuat daftar…</p>
      ) : people.top.length === 0 ? (
        <p className="quiet left">Belum ada yang menang. Jadilah yang pertama.</p>
      ) : (
        <ol className="people">
          {people.top.map((p, i) => (
            <li key={p.code} className={p.code === people.code ? "you" : ""}>
              <span className="rank">{i + 1}</span>
              <Avatar id={p.avatar} />
              <span className="who">
                <b>{p.name}</b>
                <small>
                  {twin(p) && `${p.code}, `}
                  {p.wins} menang, {p.matches} main
                </small>
              </span>
              {p.code === people.code ? (
                <small>Kamu</small>
              ) : (
                people.member && (
                  <>
                    <FriendButton person={p} />
                    <DuelButton person={p} />
                  </>
                )
              )}
            </li>
          ))}
        </ol>
      )}
      {people && !people.member && <LoginPrompt text="Masuk supaya namamu bisa ada di papan ini, dan kamu bisa menantang mereka duel." />}
    </>
  );
}

function DuelButton({ person }: { person: Person }) {
  if (person.status !== "online") return <small>{person.status === "busy" ? "Di room" : "Offline"}</small>;
  return (
    <button className="primary" onClick={() => ask("challenge", { player: person.code })} aria-label={`Tantang ${person.name} duel`}>
      Duel
    </button>
  );
}

/** Menambah teman, atau menerima kalau orang itu sudah meminta duluan. */
export function FriendButton({ person }: { person: Person }) {
  const { people } = useNet();
  const has = (l: Person[]) => l.some((p) => p.code === person.code);
  if (!people?.member || person.code === people.code || has(people.friends)) return null;
  if (has(people.sent)) return <small>Diminta</small>;
  if (has(people.requests)) return <button onClick={() => ask("accept_friend", { player: person.code })}>Terima</button>;
  return (
    <button
      className="icon"
      aria-label={`Tambah ${person.name} sebagai teman`}
      onClick={async () => (await ask("befriend", { player: person.code })) && notify(`Permintaan dikirim ke ${person.name}.`)}
    >
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <circle cx="9.5" cy="8" r="4" />
        <path d="M2.5 20c.6-4 3.3-6 7-6 1.5 0 2.8.3 3.9 1M18 13.5v7M14.5 17h7" />
      </svg>
    </button>
  );
}

/** Teman, di menu Pemain. */
export function FriendsPage() {
  return (
    <Page title="Pemain">
      <PeopleTabs />
      <section className="panel">
        <Friends />
      </section>
    </Page>
  );
}

function Friends() {
  const people = useFreshPeople();
  const [code, setCode] = useState("");
  const [removing, setRemoving] = useState(""); // kode teman yang akan dihapus

  async function copy() {
    try {
      await navigator.clipboard.writeText(people!.code);
      notify("Kode disalin.");
    } catch {
      notify(`Kodemu ${people!.code}`);
    }
  }
  async function add(e: React.FormEvent) {
    e.preventDefault();
    if (await ask("befriend", { player: code })) {
      setCode("");
      notify("Permintaan dikirim.");
    }
  }

  if (!people)
    return (
      <p className="quiet left">Memuat daftar…</p>
    );
  if (!people.member)
    return (
      <>
        <LoginPrompt text="Masuk untuk menambah teman dan menantang mereka duel. Teman yang sudah ada di sini ikut ke akunmu saat pertama kali masuk." />
      </>
    );
  const who = (p: Person, info: string) => (
    <>
      <Avatar id={p.avatar} />
      <span className="who">
        <b>{p.name}</b>
        <small>{info}</small>
      </span>
    </>
  );
  // Yang bisa ditantang di atas.
  const order = { online: 0, busy: 1, offline: 2 };
  const friends = [...people.friends].sort((a, b) => order[a.status!] - order[b.status!]);
  return (
    <>
      <div className="mycode">
        <span>
          <small>Kodemu</small>
          <strong>{people.code}</strong>
        </span>
        <button onClick={copy}>Salin</button>
      </div>
      <form className="join" onSubmit={add}>
        <input
          value={code}
          onChange={(e) => setCode(e.target.value.toUpperCase().replace(/[^A-Z0-9]/g, "").slice(0, 6))}
          placeholder="Kode teman"
          aria-label="Kode teman"
          autoCapitalize="characters"
          autoComplete="off"
          spellCheck={false}
        />
        <button disabled={code.length !== 6}>Tambah</button>
      </form>

      {people.requests.length > 0 && (
        <>
          <h3>Minta berteman</h3>
          <ul className="people">
            {people.requests.map((p) => (
              <li key={p.code}>
                {who(p, p.code)}
                <button className="link" onClick={() => ask("unfriend", { player: p.code })} aria-label={`Tolak ${p.name}`}>
                  Tolak
                </button>
                <button className="primary" onClick={() => ask("accept_friend", { player: p.code })} aria-label={`Terima ${p.name}`}>
                  Terima
                </button>
              </li>
            ))}
          </ul>
        </>
      )}

      <h3>Temanmu</h3>
      {friends.length === 0 ? (
        <p className="quiet left">Belum ada. Tambah lewat kode, papan juara, atau lobi room.</p>
      ) : (
        <ul className="people">
          {friends.map((p) =>
            removing === p.code ? (
              <li key={p.code}>
                {who(p, "Hapus dari teman?")}
                <button className="link" onClick={() => setRemoving("")}>
                  Batal
                </button>
                <button
                  className="danger"
                  onClick={() => {
                    setRemoving("");
                    ask("unfriend", { player: p.code });
                  }}
                >
                  Hapus
                </button>
              </li>
            ) : (
              <li key={p.code}>
                {who(p, p.code)}
                <button className="link" onClick={() => setRemoving(p.code)} aria-label={`Hapus ${p.name} dari teman`}>
                  Hapus
                </button>
                <DuelButton person={p} />
              </li>
            ),
          )}
        </ul>
      )}

      {people.sent.length > 0 && (
        <>
          <h3>Menunggu dikonfirmasi</h3>
          <ul className="people">
            {people.sent.map((p) => (
              <li key={p.code}>
                {who(p, p.code)}
                <button className="link" onClick={() => ask("unfriend", { player: p.code })} aria-label={`Batalkan permintaan ke ${p.name}`}>
                  Batalkan
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
    </>
  );
}

/** Tantangan yang masuk, atau yang sedang menunggu jawaban. */
export function DuelDialogs() {
  const { duels, duelsAt } = useNet();
  const offer = duels.incoming[0];
  const more = duels.incoming.length - 1;

  useEffect(() => {
    if (!offer) return;
    sounds.turn();
    navigator.vibrate?.([60, 60, 60]);
  }, [offer?.id]);

  if (offer) {
    const answer = (accept: boolean) => ask("answer", { challenge: offer.id, accept });
    return (
      <Dialog
        key={offer.id}
        title="Tantangan duel"
        footer={
          <>
            <button onClick={() => answer(false)}>Tolak</button>
            <button className="primary" onClick={() => answer(true)}>
              Terima
            </button>
          </>
        }
      >
        <Rival offer={offer} at={duelsAt} text="menantangmu duel satu lawan satu." />
        {more > 0 && <p className="quiet">{more} tantangan lain menunggu.</p>}
      </Dialog>
    );
  }
  if (duels.outgoing) {
    return (
      <Dialog key={duels.outgoing.id} title="Menunggu jawaban" footer={<button onClick={() => ask("cancel")}>Batalkan</button>}>
        <Rival offer={duels.outgoing} at={duelsAt} text="belum menjawab tantanganmu." />
      </Dialog>
    );
  }
  return null;
}

function Rival({ offer, at, text }: { offer: DuelOffer; at: number; text: string }) {
  const [now, setNow] = useState(() => performance.now());
  useEffect(() => {
    const t = setInterval(() => setNow(performance.now()), 250);
    return () => clearInterval(t);
  }, []);
  const left = Math.max(0, Math.ceil((offer.left_ms - Math.max(0, now - at)) / 1000));
  return (
    <div className="duel">
      <Avatar id={offer.with.avatar} />
      <b>{offer.with.name}</b>
      <small>Kode {offer.with.code}</small>
      <p>
        {text} <span className="nowrap">{left} detik lagi.</span>
      </p>
    </div>
  );
}
