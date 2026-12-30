import { useEffect, useRef, useState } from "react";
import { preloadCards } from "./Card";
import { GoogleButton } from "./Google";
import { Home, ProfileForm } from "./Home";
import { Lobby } from "./Lobby";
import { cancelNewAccount, closeDoor, connect, notify, openInvite, playEasy, setGuide, useNet } from "./net";
import { DuelDialogs } from "./People";
import { Table } from "./Table";
import { TermsGate } from "./Terms";
import { Intro, Tutorial } from "./Tutorial";
import { Dialog } from "./ui";

const codeInURL = () => location.pathname.match(/^\/r\/([A-Za-z0-9]{5})\/?$/)?.[1].toUpperCase() ?? null;

export function App() {
  const net = useNet();
  const { room, profile, status, loaded } = net;
  const [invite, setInvite] = useState(codeInURL);
  const joining = useRef(false);

  // Tautan undangan langsung membawa pemain ke room begitu ia punya nama.
  useEffect(() => {
    if (!invite || status !== "online" || joining.current) return;
    if (room) {
      if (room.code !== invite) notify(`Kamu masih di room ${room.code}. Keluar dulu, lalu buka lagi tautannya.`);
      setInvite(null);
      return;
    }
    joining.current = true;
    openInvite(invite).finally(() => {
      joining.current = false;
      setInvite(null);
    });
  }, [invite, status, room]);

  const path = room && room.mode !== "practice" ? `/r/${room.code}` : invite || net.door ? `/r/${invite ?? net.door!.code}` : "/";
  useEffect(() => {
    if (location.pathname !== path) history.replaceState(null, "", path);
  }, [path]);

  // Permainan yang mulai menutup panduan yang masih terbuka di lobi.
  const playing = room?.status === "playing";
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
        <p className="quiet">{status === "connecting" ? "Menyambung ke server…" : "Masuk ke room…"}</p>
      </main>
    );
  } else if (!room) {
    screen = <Home />;
  } else if (room.status === "lobby" || !room.match) {
    screen = <Lobby room={room} />;
  } else {
    screen = <Table room={room} match={room.match} receivedAt={net.roomAt} />;
  }

  return (
    <>
      {screen}
      {profile && loaded && !net.mustAccept && status === "connecting" && (
        <div className="banner" role="status">
          Sambungan terputus. Menyambung lagi…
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
      {!room && !net.mustAccept && status === "online" && <DuelDialogs />}
      {!room && !invite && net.door && <Door {...net.door} />}
      {net.notice && <Toast key={net.notice.id} text={net.notice.text} />}
    </>
  );
}

/** Tautan undangan yang belum bisa dimasuki, beserta alasannya. */
function Door({ code, message }: { code: string; message: string }) {
  const [busy, setBusy] = useState(false);
  return (
    <Dialog
      title={`Room ${code}`}
      onClose={closeDoor}
      footer={
        <>
          <button onClick={closeDoor}>Ke beranda</button>
          <button className="primary" disabled={busy} onClick={() => (setBusy(true), openInvite(code).finally(() => setBusy(false)))}>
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

export function Wordmark() {
  return (
    <h1 className="wordmark">
      <span className="stars" aria-hidden="true">
        ★★
      </span>
      Jendral
      <small>Kartu ala Manado</small>
    </h1>
  );
}
