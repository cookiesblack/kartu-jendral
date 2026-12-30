import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties, type RefObject } from "react";
import { Avatar } from "./Avatar";
import { Floats } from "./Emotes";
import { ask, enterRoom, useNet } from "./net";
import { HowToPlay } from "./Rules";
import { ReadyNote } from "./Lobby";
import { Opponent, Pile, Standings, Vote, useCue, useEffects, useStage } from "./Table";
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
      {table ? <WatchTable room={room} match={match} receivedAt={receivedAt} /> : <Waiting room={room} receivedAt={receivedAt} />}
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
  const [stage] = useStage(match); // hasilnya menunggu kartu terakhir sampai di meja
  const list = useRef<HTMLUListElement>(null);
  const laid = useLaid(match, list);
  const shown = match.deal ? { ...match, turn: -1 } : match; // giliran belum mulai
  const turn = match.turn >= 0 ? seats[match.turn].name : "";
  return (
    <>
      <ul className={`opponents all n${n}`} ref={list}>
        {seats.map((s, i) => (
          <Opponent key={s.id} room={room} match={shown} seat={i} receivedAt={receivedAt} plan={null} laid={laid?.seat === i} />
        ))}
      </ul>
      {match.vote && <Vote key={`vote-${match.vote.id}`} room={room} vote={match.vote} receivedAt={receivedAt} />}
      <Pile room={room} match={match} from={() => ({ "--from-x": `${laid?.x ?? 0}px`, "--from-y": `${laid?.y ?? 0}px` }) as CSSProperties} fly={laid?.seq}>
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
      {match.result && stage !== "play" && closed !== match.no && (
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

const LAID_MS = 1600;

/**
 * Kartu yang baru saja dikeluarkan, beserta jarak kursi pemainnya dari tengah
 * meja. Kartu yang sudah ada saat penonton datang atau tersambung lagi tidak
 * dihitung, jadi tidak ada yang diputar ulang. Hanya yang terbaru yang terbang.
 */
function useLaid(match: Match, list: RefObject<HTMLUListElement | null>) {
  const { status } = useNet();
  const top = match.table.at(-1);
  const id = top ? `${match.no}-${top.seq}` : "";
  const seen = useRef(id);
  const missed = useRef(false);
  const [laid, setLaid] = useState<{ seq: number; seat: number; x: number; y: number } | null>(null);

  useEffect(() => {
    if (status !== "online") missed.current = true;
  }, [status]);

  useLayoutEffect(() => {
    const fresh = !missed.current && id !== seen.current;
    seen.current = id;
    missed.current = false;
    if (!fresh || !top) return;
    const seat = list.current?.children[top.seat]?.querySelector(".ring")?.getBoundingClientRect();
    const pile = list.current?.parentElement?.querySelector(".pile")?.getBoundingClientRect();
    if (!seat || !pile) return;
    setLaid({ seq: top.seq, seat: top.seat, x: seat.x + seat.width / 2 - pile.x - pile.width / 2, y: seat.y + seat.height / 2 - pile.y - pile.height / 2 });
  }, [match]);

  useEffect(() => {
    if (!laid) return;
    const t = setTimeout(() => setLaid(null), LAID_MS);
    return () => clearTimeout(t);
  }, [laid]);
  return laid;
}

/** Lobi dari mata penonton. */
function Waiting({ room, receivedAt }: { room: Room; receivedAt: number }) {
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
                <small>{[i === room.host && "Pembuat room", s.bot && "Komputer", !s.connected && "Terputus"].filter(Boolean).join(", ") || (room.permanent && !s.wants_next ? "Belum siap" : "Siap")}</small>
              </span>
              {seats.some((x) => x.score) && <Score seats={seats} seat={s} />}
            </li>
          ))}
        </ul>
        <p>{full ? "Room ini penuh." : seats.length ? "Masih ada kursi kosong." : "Belum ada pemain."} Kamu bisa terus menonton sampai permainannya mulai.</p>
      </section>
      <div className="dock">
        {room.permanent && <ReadyNote room={room} receivedAt={receivedAt} />}
        {full ? (
          !room.permanent && <p>Menunggu {host} memulai</p>
        ) : (
          <button className="primary" onClick={() => enterRoom(room.code)}>
            Ikut main
          </button>
        )}
      </div>
    </>
  );
}
