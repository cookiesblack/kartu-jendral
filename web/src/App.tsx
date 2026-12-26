import { useEffect, useRef, useState } from "react";
import { preloadCards } from "./Card";
import { Home, ProfileForm } from "./Home";
import { Lobby } from "./Lobby";
import { ask, connect, playEasy, setGuide, useNet } from "./net";
import { DuelDialogs } from "./People";
import { Table } from "./Table";
import { TermsGate } from "./Terms";
import { Intro, Tutorial } from "./Tutorial";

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
      setInvite(null);
      return;
    }
    joining.current = true;
    ask("join", { code: invite }).finally(() => {
      joining.current = false;
      setInvite(null);
    });
  }, [invite, status, room]);

  const path = room && room.mode !== "practice" ? `/r/${room.code}` : invite ? `/r/${invite}` : "/";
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
          <ProfileForm submit={invite ? "Masuk room" : "Lanjut"} />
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
      {net.notice && <Toast key={net.notice.id} text={net.notice.text} />}
    </>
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
