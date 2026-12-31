import { useEffect, useRef, useState, type ReactNode } from "react";
import { preloadCards } from "./Card";
import { ClassicHome } from "./Classic";
import { GoogleButton } from "./Google";
import { GuidePage, Home, ProfileForm, RoomsPage } from "./Home";
import { Lobby } from "./Lobby";
import { ask, cancelNewAccount, closeDoor, connect, enterRoom, notify, playEasy, setGuide, useNet } from "./net";
import { Nav, type PageName } from "./Nav";
import { DuelDialogs, FriendsPage, PlayersPage, TopPage } from "./People";
import { Table } from "./Table";
import { TermsGate } from "./Terms";
import { useTheme } from "./theme";
import { Intro, Tutorial } from "./Tutorial";
import { Dialog, PIN_MIN, PinInput } from "./ui";
import logo from "./tarsius.svg";
import { Watch } from "./Watch";

const codeInURL = () => location.pathname.match(/^\/r\/([A-Za-z0-9]{5})\/?$/)?.[1].toUpperCase() ?? null;

// Setiap halaman menu punya alamat sendiri, misalnya /pemain-aktif?hal=2.
const PAGES: Record<PageName, string> = { rooms: "/room-publik", players: "/pemain-aktif", friends: "/teman", top: "/papan-juara", guide: "/cara-main" };
interface Place {
  name?: PageName; // tidak ada berarti beranda
  page: number;
}
const placeInURL = (): Place => ({
  name: (Object.keys(PAGES) as PageName[]).find((l) => PAGES[l] === location.pathname.replace(/\/$/, "")),
  page: Math.min(9999, Math.max(1, parseInt(new URLSearchParams(location.search).get("hal") ?? "") || 1)),
});
const urlOf = ({ name, page }: Place) => (name ? PAGES[name] + (page > 1 ? `?hal=${page}` : "") : "/");

export function App() {
  const net = useNet();
  const theme = useTheme();
  const { room, profile, status, loaded } = net;
  const [invite, setInvite] = useState(codeInURL);
  const joining = useRef(false);
  const [place, setPlace] = useState(placeInURL);
  const watching = useRef(false);
  watching.current = !!room?.watching;

  // Tombol kembali di browser atau HP. Penonton keluar, yang duduk tetap di room-nya.
  useEffect(() => {
    const moved = () => {
      setPlace(placeInURL());
      if (watching.current) ask("leave");
    };
    window.addEventListener("popstate", moved);
    return () => window.removeEventListener("popstate", moved);
  }, []);

  // Dari beranda alamatnya bertambah satu, dan antar halaman menu hanya diganti,
  // jadi sekali kembali selalu ke beranda.
  const go = (name?: PageName) => {
    scrollTo(0, 0);
    if (name === place.name) return place.page > 1 ? setPlace({ name, page: 1 }) : undefined;
    if (!name) return history.state?.fromHome ? history.back() : setPlace({ page: 1 });
    const next = { name, page: 1 };
    if (place.name) history.replaceState(history.state, "", urlOf(next));
    else history.pushState({ fromHome: true }, "", urlOf(next));
    setPlace(next);
  };
  const turnPage = (page: number) => setPlace({ ...place, page });

  // Tautan undangan langsung membawa pemain ke room begitu ia punya nama.
  useEffect(() => {
    if (!invite || status !== "online" || joining.current) return;
    if (room) {
      if (room.code !== invite) notify("Kamu masih di room lain. Keluar dulu, lalu buka lagi tautannya.");
      setInvite(null);
      return;
    }
    joining.current = true;
    enterRoom(invite, { link: true }).finally(() => {
      joining.current = false;
      setInvite(null);
    });
  }, [invite, status, room]);

  // Alamat room dipakai untuk masuk, jadi penonton tetap di alamat beranda atau daftarnya.
  const door = net.door && !net.door.watch ? net.door.code : null;
  const path = room && room.mode !== "practice" && !room.watching ? `/r/${room.code}` : invite || door ? `/r/${invite ?? door}` : urlOf(place);
  useEffect(() => {
    const now = location.pathname + (place.name ? location.search : "");
    if (now !== path) history.replaceState(history.state, "", path);
  }, [path, place]);

  // Permainan yang mulai menutup panduan yang masih terbuka di lobi.
  const playing = room?.status === "playing" && !room.watching;
  useEffect(() => {
    if (playing && net.guide) setGuide("");
  }, [playing, net.guide]);

  useEffect(() => {
    if (net.easyNext && status === "online" && !room) playEasy();
  }, [net.easyNext, status, room]);

  const named = !!profile;
  useEffect(() => {
    if (named) preloadCards();
  }, [named]);

  let screen;
  if (net.mustAccept || (!profile && !net.terms)) {
    screen = <TermsGate />;
  } else if (net.claiming) {
    screen = (
      <main className="home">
        <Wordmark />
        <p className="quiet">Membuka akunmu…</p>
      </main>
    );
  } else if (net.guide === "tutorial") {
    screen = <Tutorial />;
  } else if (net.guide === "intro" && !invite) {
    screen = <Intro />;
  } else if (!profile) {
    screen = (
      <main className="home">
        <Wordmark />
        <section className="panel">
          <h2>{invite ? `Masuk room ${invite}` : "Siapa namamu?"}</h2>
          {net.newAccount !== null ? (
            <p>
              Akun <b>{net.newAccount}</b> baru pertama kali dipakai di Jendral. Pilih nama untuk pemainmu.
            </p>
          ) : (
            net.googleURL && (
              <>
                <GoogleButton />
                <p className="or">atau main sebagai tamu</p>
              </>
            )
          )}
          <ProfileForm submit={invite ? "Masuk room" : "Lanjut"} />
          {net.newAccount !== null && (
            <button className="link" onClick={cancelNewAccount}>
              Batal
            </button>
          )}
        </section>
      </main>
    );
  } else if (!loaded || (invite && !room)) {
    screen = (
      <main className="home">
        <Wordmark />
        <p className="quiet">{net.updating ? "Server sedang diperbarui…" : status === "connecting" ? "Menyambung ke server…" : "Masuk ke room…"}</p>
      </main>
    );
  } else if (!room) {
    const page = { page: place.page, onPage: turnPage, onBack: () => go() };
    const pages: Record<PageName, () => ReactNode> = {
      rooms: () => <RoomsPage {...page} />,
      players: () => <PlayersPage {...page} />,
      friends: () => <FriendsPage />,
      top: () => <TopPage />,
      guide: () => <GuidePage />,
    };
    // Kain Merah hanya punya halaman daftar. Yang lain terbuka sebagai lembar di berandanya.
    const paged = place.name && (theme === "teras" || place.name === "rooms" || place.name === "players");
    screen = <Nav value={{ at: place.name, go }}>{paged ? pages[place.name!]() : theme === "teras" ? <Home /> : <ClassicHome key={place.name} at={place.name} go={go} />}</Nav>;
  } else if (room.watching) {
    screen = <Watch room={room} receivedAt={net.roomAt} />;
  } else if (room.status === "lobby" || !room.match) {
    screen = <Lobby room={room} receivedAt={net.roomAt} />;
  } else {
    screen = <Table room={room} match={room.match} receivedAt={net.roomAt} />;
  }

  return (
    <>
      {screen}
      {profile && loaded && !net.mustAccept && status === "connecting" && (
        <div className="banner" role="status">
          {net.updating ? "Server sedang diperbarui. Room-mu tersimpan, tunggu sebentar…" : "Sambungan terputus. Menyambung lagi…"}
        </div>
      )}
      {status === "replaced" && (
        <div className="cover">
          <p>Permainan ini sedang dibuka di tab atau perangkat lain.</p>
          <button className="primary" onClick={connect}>
            Main di sini
          </button>
        </div>
      )}
      {(!room || room.watching) && !net.mustAccept && status === "online" && <DuelDialogs />}
      {(!room || room.watching) && !invite && net.door && <Door key={net.door.code} {...net.door} />}
      {net.notice && <Toast key={net.notice.id} text={net.notice.text} />}
    </>
  );
}

/** Room yang meminta PIN, atau tautan undangan yang belum bisa dimasuki. */
function Door({ code, message, pin: locked, watch }: { code: string; message: string; pin: boolean; watch?: boolean }) {
  const [busy, setBusy] = useState(false);
  const [pin, setPin] = useState("");
  const enter = (how: Parameters<typeof enterRoom>[1]) => {
    setBusy(true);
    enterRoom(code, { ...how, watch }).finally(() => setBusy(false));
  };
  if (locked) {
    return (
      <Dialog title={`Room ${code}`} onClose={closeDoor}>
        <form
          className="profile"
          onSubmit={(e) => {
            e.preventDefault();
            enter({ pin });
          }}
        >
          <label>
            PIN room
            <PinInput value={pin} onChange={setPin} autoFocus />
          </label>
          <p className={message ? "error" : "quiet left"} role={message ? "alert" : undefined}>
            {message || "Room ini memakai PIN. Minta PIN-nya ke pembuat room."}
          </p>
          <button className="primary" disabled={busy || pin.length < PIN_MIN}>
            {watch ? "Tonton" : "Masuk"}
          </button>
        </form>
      </Dialog>
    );
  }
  return (
    <Dialog
      title={`Room ${code}`}
      onClose={closeDoor}
      footer={
        <>
          <button onClick={closeDoor}>Ke beranda</button>
          <button className="primary" disabled={busy} onClick={() => enter({ link: true })}>
            Coba lagi
          </button>
        </>
      }
    >
      <p role="alert">{message}</p>
    </Dialog>
  );
}

/** Popover supaya pesan tetap terlihat di atas dialog yang sedang terbuka. */
function Toast({ text }: { text: string }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => ref.current?.showPopover(), []);
  return (
    <div className="toast" role="alert" popover="manual" ref={ref}>
      {text}
    </div>
  );
}

/** small untuk halaman yang sudah punya judul sendiri. */
export function Wordmark({ small }: { small?: boolean }) {
  const Tag = small ? "div" : "h1";
  return (
    <Tag className="wordmark">
      <img src={logo} alt="" width="64" height="61" />
      <span>
        main<b>jendral</b>.com
      </span>
      <small>Permainan kartu ala Manado</small>
    </Tag>
  );
}
