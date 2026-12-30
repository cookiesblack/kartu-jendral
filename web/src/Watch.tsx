import { useState, type CSSProperties } from "react";
import { Avatar } from "./Avatar";
import { Floats } from "./Emotes";
import { ask, enterRoom } from "./net";
import { HowToPlay } from "./Rules";
import { Opponent, Pile, Standings, Vote, useCue, useEffects } from "./Table";
import { roomName, type Match, type Room } from "./types";
import { Dialog, HelpButton, Score, SoundToggle } from "./ui";

/** Meja dari mata penonton: hanya yang juga terlihat semua orang di meja. */
export function Watch({ room, receivedAt }: { room: Room; receivedAt: number }) {
  const [help, setHelp] = useState(false);
  const { match } = room;
  const table = room.status !== "lobby" && match;
  return (
    <main className={table ? "table watch" : "lobby"}>
      <nav>
        <button className="link" onClick={() => ask("leave")}>
          Keluar
        </button>
        <span className="spacer">
          {table && roomName(room.name, room.seats[room.host]?.name)}
          <small>{room.watchers} menonton</small>
        </span>
        <SoundToggle />
        <HelpButton onClick={() => setHelp(true)} />
      </nav>
      {table ? <WatchTable room={room} match={match} receivedAt={receivedAt} /> : <Waiting room={room} />}
      {help && <HowToPlay rules={room.rules} onClose={() => setHelp(false)} />}
    </main>
  );
}

function WatchTable({ room, match, receivedAt }: { room: Room; match: Match; receivedAt: number }) {
  const { seats } = room;
  const n = seats.length;
  useEffects(room, match);
  const cue = useCue(room, match);
  const [closed, setClosed] = useState(0); // hasil pertandingan ini sudah ditutup
  const from = (seat: number): CSSProperties => ({ "--from-x": `${((seat / (n - 1)) * 2 - 1) * 38}vw`, "--from-y": "-26vh" }) as CSSProperties;
  const shown = match.deal ? { ...match, turn: -1 } : match; // giliran belum mulai
  const turn = match.turn >= 0 ? seats[match.turn].name : "";
  return (
    <>
      <ul className={`opponents all n${n}`}>
        {seats.map((s, i) => (
          <Opponent key={s.id} room={room} match={shown} seat={i} receivedAt={receivedAt} plan={null} />
        ))}
      </ul>
      {match.vote && <Vote key={`vote-${match.vote.id}`} room={room} vote={match.vote} receivedAt={receivedAt} />}
      <Pile room={room} match={match} from={from}>
        <Floats room={room} />
      </Pile>
      <div className="cue" aria-hidden="true">
        {cue && <b key={cue.key}>{cue.text}</b>}
      </div>
      <section className="mine watching" aria-label="Menonton">
        <p role="status">
          {match.result
            ? "Permainan selesai. Menunggu permainan berikutnya."
            : match.deal
              ? "Kartu sedang dibagikan…"
              : match.vote
                ? "Permainan berhenti sebentar"
                : match.paused
                  ? "Menunggu pemain tersambung lagi…"
                  : match.answering
                    ? `Menunggu jawaban ${turn}`
                    : `Giliran ${turn}`}
        </p>
        <small>Kamu menonton. Kartu di tangan pemain tidak terlihat.</small>
      </section>
      {match.result && closed !== match.no && (
        <Dialog
          title={`${seats[match.result.ranks.indexOf(1)].name} menang`}
          onClose={() => setClosed(match.no)}
          footer={
            <>
              <button onClick={() => ask("leave")}>Berhenti menonton</button>
              <button className="primary" onClick={() => setClosed(match.no)}>
                Lihat meja
              </button>
            </>
          }
        >
          <Standings room={room} match={match} />
          <p className="quiet">Permainan berikutnya tampil sendiri begitu dimulai.</p>
        </Dialog>
      )}
    </>
  );
}

/** Lobi dari mata penonton. */
function Waiting({ room }: { room: Room }) {
  const { seats, rules } = room;
  const host = seats[room.host]?.name;
  const full = seats.length >= rules.max_players;
  return (
    <>
      <h1 className="room-name">
        <bdi>{roomName(room.name, host)}</bdi>
      </h1>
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
                <small>{[i === room.host && "Pembuat room", s.bot && "Komputer", !s.connected && "Terputus"].filter(Boolean).join(", ") || "Siap"}</small>
              </span>
              {seats.some((x) => x.score) && <Score seats={seats} seat={s} />}
            </li>
          ))}
        </ul>
        <p>{full ? "Room ini penuh." : "Masih ada kursi kosong."} Kamu bisa terus menonton sampai permainannya mulai.</p>
      </section>
      <div className="dock">
        {full ? (
          <p>Menunggu {host} memulai</p>
        ) : (
          <button className="primary" onClick={() => enterRoom(room.code)}>
            Ikut main
          </button>
        )}
      </div>
    </>
  );
}
