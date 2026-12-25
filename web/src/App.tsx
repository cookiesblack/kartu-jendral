import { useEffect, useRef, useState } from "react";
import { Home, ProfileForm } from "./Home";
import { Lobby } from "./Lobby";
import { ask, connect, useNet } from "./net";
import { Table } from "./Table";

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

  const path = room?.mode === "private" ? `/r/${room.code}` : invite ? `/r/${invite}` : "/";
  useEffect(() => {
    if (location.pathname !== path) history.replaceState(null, "", path);
  }, [path]);

  let screen;
  if (!profile) {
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
      {profile && loaded && status === "connecting" && (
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
      {net.notice && (
        <div className="toast" role="alert" key={net.notice.id}>
          {net.notice.text}
        </div>
      )}
    </>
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
