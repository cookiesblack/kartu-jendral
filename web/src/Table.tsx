import { useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode, type RefObject } from "react";
import { Avatar } from "./Avatar";
import { Card, SIGNS, almostFour, cardName, comboName, copies, isJoker, sortHand } from "./Card";
import { Arriving, Deal, planDeal, type DealPlan } from "./Deal";
import { EmoteBar, Floats } from "./Emotes";
import { Finale } from "./Finale";
import { ask, request, useNet } from "./net";
import { HowToPlay } from "./Rules";
import { sounds } from "./sound";
import { useTheme } from "./theme";
import { roomName, standing, type CardCode, type GameEvent, type Level, type Match, type Reply, type Room } from "./types";
import { Dialog, HelpButton, Score, SoundToggle } from "./ui";

/** Nama tingkat lawan komputer. */
export const LEVELS: Record<Level, string> = { easy: "Mudah", medium: "Sedang", hard: "Sulit" };

export function Table({ room, match: live, receivedAt }: { room: Room; match: Match; receivedAt: number }) {
  const { you, seats } = room;
  const { match, plan, flip, finish } = useDeal(live);
  const myTurn = match.turn === you;
  const classic = useTheme() === "merah"; // hanya mengubah kepala meja, keadaan meja tetap
  const [open, setOpen] = useState<"" | "menu" | "help" | "leave" | "reshuffle">("");
  const [emoting, setEmoting] = useState(false);
  const [stage, setStage] = useStage(match);
  useEffects(room, match);
  const cue = useCue(room, match);
  const asked = !!match.vote && !match.vote.agreed[you];
  useTitle(asked ? "Kocok ulang?" : myTurn && match.answering ? "Balas dengan Joker?" : myTurn ? "Giliranmu!" : "");

  const alone = !seats.some((s, i) => i !== you && !s.bot && !s.left); // komputer selalu setuju

  // Lawan diurutkan menurut giliran, mulai dari pemain sesudah kita.
  const others = seats.map((_, i) => (you + 1 + i) % seats.length).slice(0, -1);
  const table = useRef<HTMLElement>(null);
  const laid = useLaid(match, table, others, you);

  return (
    <main ref={table} className={`table ${plan ? "dealing" : flip ? "dealt" : ""}`} data-turn={myTurn || undefined}>
      {emoting ? (
        <nav>
          <EmoteBar onClose={() => setEmoting(false)} />
        </nav>
      ) : (
        <nav>
          {classic ? (
            <button className="link" onClick={() => setOpen("leave")}>
              Keluar
            </button>
          ) : (
            <button className="icon" onClick={() => setOpen("leave")} aria-label="Keluar">
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="M10 4H5.5A1.5 1.5 0 0 0 4 5.5v13A1.5 1.5 0 0 0 5.5 20H10M15 8l4 4-4 4M19 12H9" />
              </svg>
            </button>
          )}
          <span className="spacer">
            {room.mode === "practice" ? "Lawan Komputer" : classic ? room.code : roomName(room.name, seats[room.host]?.name)}
            {room.mode === "practice" && <small>Tingkat {LEVELS[room.level ?? "medium"].toLowerCase()}</small>}
            {!classic && room.mode !== "practice" && <small>Kode {room.code}</small>}
            {!!room.watchers && <small>{room.watchers} menonton</small>}
          </span>
          {classic ? (
            <>
              <button className="link" disabled={!!match.deal || !!match.result || !!match.vote} onClick={() => setOpen("reshuffle")}>
                Kocok ulang
              </button>
              <button className="icon emoji" onClick={() => setEmoting(true)} aria-label="Emotikon">
                😂
              </button>
              <SoundToggle />
              <HelpButton onClick={() => setOpen("help")} />
            </>
          ) : (
            <>
              <button className="icon" onClick={() => setEmoting(true)} aria-label="Emotikon">
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <circle cx="12" cy="12" r="8.5" />
                  <path d="M8.3 14.2c1.7 2.6 5.7 2.6 7.4 0M9 9.5v.3M15 9.5v.3" />
                </svg>
              </button>
              <button className="icon" onClick={() => setOpen("menu")} aria-label="Menu meja" aria-haspopup="dialog">
                <svg viewBox="0 0 24 24" aria-hidden="true">
                  <path d="M12 5.5v.01M12 12v.01M12 18.5v.01" strokeWidth="3.4" />
                </svg>
              </button>
            </>
          )}
        </nav>
      )}

      <ul className={`opponents n${others.length}`}>
        {others.map((i) => (
          <Opponent key={seats[i].id} room={room} match={match} seat={i} receivedAt={receivedAt} plan={plan} laid={laid?.seat === i} />
        ))}
      </ul>

      {match.vote && <Vote key={`vote-${match.vote.id}`} room={room} vote={match.vote} receivedAt={receivedAt} />}
      <Pile room={room} match={match} laid={laid}>
        <Floats room={room} />
      </Pile>
      <div className="cue" aria-hidden="true">
        {cue && <b key={cue.key}>{cue.text}</b>}
      </div>
      <Hand key={`tangan-${match.no}`} room={room} match={match} receivedAt={receivedAt} />
      {plan && <Deal key={`bagi-${match.no}`} plan={plan} you={you} onDone={finish} />}

      {open === "menu" && (
        <Dialog title="Menu meja" onClose={() => setOpen("")}>
          <div className="menu">
            <button className="tool" disabled={!!match.deal || !!match.result || !!match.vote} onClick={() => setOpen("reshuffle")}>
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="M3.5 7H7l9.5 10h4M17.5 14l3 3-3 3M3.5 17H7l2.5-2.7M13.5 9.7 16.5 7h4M17.5 4l3 3-3 3" />
              </svg>
              <span>Kocok ulang</span>
            </button>
            <SoundToggle label />
            <HelpButton label onClick={() => setOpen("help")} />
          </div>
        </Dialog>
      )}
      {open === "help" && <HowToPlay rules={room.rules} onClose={() => setOpen("")} />}
      {open === "leave" && (
        <Dialog
          title="Keluar dari meja?"
          onClose={() => setOpen("")}
          footer={
            <>
              <button onClick={() => setOpen("")}>Tetap main</button>
              <button className="danger" onClick={() => ask("leave")}>
                Keluar
              </button>
            </>
          }
        >
          <p>
            {room.mode === "practice"
              ? "Permainan lawan komputer ini akan berakhir."
              : match.result
                ? "Kamu bisa masuk lagi dengan kode room."
                : match.places[you]
                  ? `Kartumu sudah habis, jadi peringkat ${match.places[you]} tetap milikmu.`
                  : "Komputer akan meneruskan kartumu. Kamu bisa kembali dengan kode room selama permainan belum selesai."}
          </p>
        </Dialog>
      )}
      {open === "reshuffle" && !match.vote && !match.result && !match.deal && (
        <Dialog
          title="Kocok ulang kartunya?"
          onClose={() => setOpen("")}
          footer={
            <>
              <button onClick={() => setOpen("")}>Tetap main</button>
              <button className="primary" onClick={() => (setOpen(""), ask("reshuffle", { turn: { match: match.no, seq: 0 } }))}>
                {alone ? "Kocok ulang" : "Usulkan"}
              </button>
            </>
          }
        >
          <p>Permainan ini batal tanpa pemenang, lalu kartunya dikocok dan dibagi lagi dari awal.</p>
          {!alone && <p>Semua pemain harus setuju. Permainan berhenti paling lama 20 detik sambil menunggu jawaban.</p>}
        </Dialog>
      )}
      {match.result && stage === "finale" && <Finale room={room} match={match} onDone={() => setStage("result")} />}
      {match.result && stage === "result" && !open && <Result room={room} match={match} />}
    </main>
  );
}

/**
 * Selama kartu dibagikan, meja tampil tanpa giliran dan tanpa hasil, supaya
 * tidak ada yang terbaca sebelum kartunya sampai. plan ada selama animasinya
 * tampil di layar ini, dan server menunggu sampai semua layar selesai.
 */
function useDeal(live: Match) {
  const [seen, setSeen] = useState(0);
  const [flip, setFlip] = useState(false);
  const watch = !!live.deal?.watch && seen !== live.no;
  const plan = useMemo(() => (watch ? planDeal(live) : null), [watch, live.no]);
  const was = useRef(false);
  useLayoutEffect(() => {
    const landed = was.current && !watch;
    was.current = watch;
    if (!landed) return;
    setFlip(true); // kartu sendiri dibuka
    const t = setTimeout(() => setFlip(false), 500);
    return () => clearTimeout(t);
  }, [watch]);
  const finish = () => {
    setSeen(live.no);
    request("dealt", { turn: { match: live.no, seq: 0 } });
  };
  const match: Match = live.deal ? { ...live, turn: -1, result: undefined, mine: { hand: live.mine.hand, playable: [], can_pass: false, can_declare: false } } : live;
  return { match, plan, flip, finish };
}

/** Apakah langkah terakhir seseorang di putaran ini menarik kartu sisa. */
function drew(match: Match, seat: number): boolean {
  const round = match.recent.slice(match.recent.findLastIndex((e) => e.kind === "clear") + 1);
  return round.findLast((e) => e.seat === seat)?.kind === "draw";
}

/** Kartu yang baru ditarik, sampai pemiliknya bermain lagi. */
function useDrawn(match: Match, you: number): CardCode | null {
  const { no, seq, recent } = match;
  const { hand } = match.mine;
  const last = useRef({ no, seq, hand });
  const [drawn, setDrawn] = useState<CardCode | null>(null);
  useLayoutEffect(() => {
    const seen = last.current;
    last.current = { no, seq, hand };
    if (seen.no !== no) return setDrawn(null);
    const mine = recent.findLast((e) => e.seq > seen.seq && e.seat === you && e.kind !== "clear");
    if (!mine) return; // orang lain yang bermain
    const rest = [...seen.hand];
    setDrawn(mine.kind === "draw" ? (hand.find((c) => !rest.includes(c) || !rest.splice(rest.indexOf(c), 1)) ?? null) : null);
  }, [match]);
  return drawn;
}

/** Setelah kartu terakhir mendarat: pesta dulu, baru papan hasil. */
export function useStage(match: Match) {
  const over = !!match.result;
  const [stage, setStage] = useState<"play" | "finale" | "result">(over ? "result" : "play");
  const was = useRef(over); // membuka ulang halaman tidak mengulang pestanya
  useEffect(() => {
    if (was.current === over) return;
    was.current = over;
    if (!over) return setStage("play");
    const t = setTimeout(() => setStage("finale"), 800);
    return () => clearTimeout(t);
  }, [over]);
  return [stage, setStage] as const;
}

/** Suara dan getar untuk kejadian baru sejak kiriman terakhir. */
export function useEffects(room: Room, match: Match) {
  const last = useRef({ no: 0, seq: 0, turn: -1, low: "", place: 0 });
  useEffect(() => {
    const seen = last.current;
    const fresh = seen.no === match.no;
    const events = match.recent.filter((e) => fresh && e.seq > seen.seq);
    if (events.some((e) => e.kind === "play" || e.kind === "declare")) sounds.play();
    else if (events.some((e) => e.kind === "pass" || e.kind === "draw")) sounds.pass();

    const place = match.places[room.you];
    const low = match.counts.map((n, i) => (i !== room.you && n === 1 ? i : "")).join();
    if (match.result) {
      // Suara akhir permainan ikut dengan tampilannya, lihat Finale.
    } else if (fresh && place > seen.place) {
      sounds.win(); // kartu sendiri habis, yang lain masih main
      navigator.vibrate?.([80, 60, 80, 60, 160]);
    } else if (match.turn === room.you && (!fresh || events.length || seen.turn !== match.turn)) {
      sounds.turn();
      navigator.vibrate?.([60, 40, 60]);
    } else if (fresh && low !== seen.low && events.some((e) => match.counts[e.seat] === 1)) {
      sounds.warn();
    }
    last.current = { no: match.no, seq: match.seq, turn: match.turn, low, place };
  }, [room, match]);
}

/**
 * Pemberitahuan singkat di atas kartu sendiri: sekali setiap giliran tiba, dan
 * setiap ada yang kartunya habis. Pembaca layar sudah mendapatnya dari baris
 * status.
 */
export function useCue(room: Room, match: Match) {
  const { you, seats } = room;
  const last = useRef({ no: 0, turn: "", places: match.places, voting: false, answering: false });
  const [cue, setCue] = useState<{ key: string; text: string; turn: boolean } | null>(null);
  useEffect(() => {
    if (match.deal) return; // kartu masih dibagikan
    const seen = last.current;
    const key = `${match.no}-${match.seq}`;
    const mine = match.turn === you;
    const out = seen.no === match.no ? match.places.findIndex((p, i) => p > 0 && !seen.places[i]) : -1;
    last.current = { no: match.no, turn: mine ? key : seen.turn, places: match.places, voting: !!match.vote, answering: !!match.answering };
    if (match.result) return setCue(null);
    if (seen.voting && !match.vote && seen.no === match.no) return setCue({ key: `${key}-lanjut`, text: "Tidak jadi kocok ulang", turn: false });
    const turn = mine && seen.turn !== key;
    const same = seen.no === match.no;
    if (match.answering && !seen.answering && !mine) return setCue({ key, text: `KARTU JENDRAL! Menunggu ${seats[match.turn].name}`, turn: false });
    const beaten = same && seen.answering && !match.answering ? "KARTU JENDRAL dibalas Joker" : "";
    if (!beaten && out < 0 && !turn) return mine ? undefined : setCue((c) => (c?.turn ? null : c)); // gilirannya sudah lewat
    const news = out < 0 ? "" : out === you ? `Kartumu habis, peringkat ${match.places[out]}!` : `${seats[out].name} peringkat ${match.places[out]}`;
    setCue({ key, text: [beaten, news, turn && (match.answering ? "Balas dengan Joker?" : "Giliranmu!")].filter(Boolean).join(". "), turn: !news && !beaten });
  }, [match]);
  useEffect(() => {
    if (!cue) return;
    const t = setTimeout(() => setCue(null), cue.turn ? 1800 : 2800);
    return () => clearTimeout(t);
  }, [cue]);
  return cue;
}

/** Judul tab memanggil selama giliran sendiri menunggu di tab yang tertutup. */
function useTitle(call: string) {
  useEffect(() => {
    if (!call) return;
    const title = document.title;
    let on = false;
    const show = () => {
      on = !on;
      document.title = document.hidden ? (on ? `● ${call}` : call) : title;
    };
    show();
    const t = setInterval(show, 1000);
    document.addEventListener("visibilitychange", show);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", show);
      document.title = title;
    };
  }, [call]);
}

/** Usulan kocok ulang. Letaknya di atas meja, jauh dari tombol kartu. */
export function Vote({ room, vote, receivedAt }: { room: Room; vote: NonNullable<Match["vote"]>; receivedAt: number }) {
  const { you, seats } = room;
  const [busy, setBusy] = useState(false);
  const left = useTimeLeft(vote, receivedAt);
  const mine = vote.by === you;
  const asked = vote.agreed[you] === false; // penonton tidak punya suara
  const waiting = seats.filter((_, i) => i !== you && !vote.agreed[i]).map((s) => s.name);
  useEffect(() => {
    if (!asked) return;
    sounds.turn();
    navigator.vibrate?.([60, 40, 60]);
  }, []);
  const answer = (accept: boolean) => {
    setBusy(true);
    ask("vote", { vote: vote.id, accept }).finally(() => setBusy(false));
  };
  return (
    <section className="vote" aria-label="Usulan kocok ulang">
      <p role="status">
        <b>{mine ? "Kamu minta kocok ulang" : `${seats[vote.by].name} minta kocok ulang`}</b>
        <small>{asked ? "Kalau semua setuju, permainan ini batal dan kartu dibagi lagi." : waiting.length ? `Menunggu ${waiting.join(", ")}` : ""}</small>
      </p>
      <span className="clock">{Math.ceil((left ?? 0) / 1000)}</span>
      {asked ? (
        <div>
          <button disabled={busy} onClick={() => answer(false)}>
            Tolak
          </button>
          <button className="primary" disabled={busy} onClick={() => answer(true)}>
            Setuju
          </button>
        </div>
      ) : (
        mine && (
          <div>
            <button disabled={busy} onClick={() => answer(false)}>
              Batalkan
            </button>
          </div>
        )
      )}
    </section>
  );
}

export function useTimeLeft(match: { time_left_ms: number }, receivedAt: number): number | null {
  const [now, setNow] = useState(() => performance.now());
  const limited = match.time_left_ms > 0;
  useEffect(() => {
    if (!limited) return;
    const t = setInterval(() => setNow(performance.now()), 250);
    return () => clearInterval(t);
  }, [limited]);
  return limited ? Math.max(0, match.time_left_ms - Math.max(0, now - receivedAt)) : null;
}

export function Opponent({ room, match, seat, receivedAt, plan, laid }: { room: Room; match: Match; seat: number; receivedAt: number; plan: DealPlan | null; laid?: boolean }) {
  const s = room.seats[seat];
  const teras = useTheme() === "teras";
  const roomy = teras && room.seats.length <= 4; // skor muat di sebelah nama
  const count = match.counts[seat];
  const turn = match.turn === seat;
  const left = useTimeLeft(match, receivedAt);
  const total = room.rules.turn_seconds * 1000;
  const part = turn && left !== null && total > 0 ? Math.min(1, left / total) : 1;
  const end = match.result && standing(match, room.rules, seat);
  const tag = end
    ? end.lost
      ? "Kalah"
      : end.won
        ? "Menang"
        : `Peringkat ${end.rank}`
    : match.places[seat]
      ? `Peringkat ${match.places[seat]}`
      : match.passed[seat]
        ? "Pass"
        : !turn && drew(match, seat)
          ? "Menarik kartu"
          : s.left
            ? "Diganti komputer"
            : !s.connected
              ? "Terputus"
              : "";
  const over = teras && tag === "Pass"; // ditulis di atas avatarnya
  return (
    <li className={[turn && "turn", match.passed[seat] && "passed", !s.connected && "offline", laid && "laid"].filter(Boolean).join(" ")}>
      <span className="ring" style={{ "--part": part } as CSSProperties}>
        <Avatar id={s.avatar} />
        <span className={`count ${count > 0 && count <= 3 ? "low" : ""}`} aria-label={`sisa ${count} kartu`}>
          {plan ? <Arriving plan={plan} seat={seat} /> : count}
        </span>
        {!roomy && <Score seats={room.seats} seat={s} />}
        {over && <em>Pass</em>}
      </span>
      {teras ? (
        <b>
          <span>{s.name}</span>
          {roomy && <Score seats={room.seats} seat={s} />}
        </b>
      ) : (
        <b>{s.name}</b>
      )}
      <small>{over ? "" : tag || (turn ? "Berpikir…" : count > 0 && count <= 3 ? `Sisa ${count}!` : teras ? "" : " ")}</small>
    </li>
  );
}

/** Kenapa seseorang mulai duluan, tampil sampai kartu pertama keluar. */
const STARTS: Record<NonNullable<Match["started_by"]>, string> = {
  opening_card: "memegang 3♣, jadi mulai duluan",
  lowest_card: "memegang kartu terendah, jadi mulai duluan",
  winner: "menang tadi, jadi mulai duluan",
  loser: "kalah tadi, jadi mulai duluan",
};

/** Kartu yang sedang terbang ke tengah meja, dengan letak dan ukuran asalnya. */
interface Laid {
  seq: number;
  seat: number;
  x: number; // dari tengah meja
  y: number;
  scale: number;
}

const LAID_MS = 1600;

const middle = (el: Element) => {
  const r = el.getBoundingClientRect();
  return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
};

/** Letak kartu yang baru dikeluarkan di tangan sendiri, sebelum dicabut dari sana. */
function inHand(root: Element | null, cards: CardCode[]) {
  const slots = [...(root?.querySelectorAll<HTMLElement>(".mine .slot") ?? [])];
  slots.sort((a, b) => Number(b.ariaPressed === "true") - Number(a.ariaPressed === "true")); // kartu kembar: yang dipilih dulu
  const from = cards.flatMap((c) => {
    const i = slots.findIndex((el) => el.dataset.code === c);
    return i < 0 ? [] : slots.splice(i, 1);
  });
  if (!from.length) return null;
  const spots = from.map((el) => middle(el.firstElementChild!));
  const mean = (list: number[]) => list.reduce((a, b) => a + b, 0) / list.length;
  return { x: mean(spots.map((p) => p.x)), y: mean(spots.map((p) => p.y)), width: (from[0].firstElementChild as HTMLElement).offsetWidth };
}

/**
 * Kartu yang baru saja dikeluarkan: dari kursi pemainnya, atau dari tangan
 * sendiri. Kartu yang sudah ada saat meja dibuka atau tersambung lagi tidak
 * dihitung, jadi tidak ada yang diputar ulang. Hanya yang terbaru yang terbang.
 * order adalah kursi menurut urutan tampilnya di atas meja.
 */
export function useLaid(match: Match, root: RefObject<HTMLElement | null>, order: number[], you = -1): Laid | null {
  const { status } = useNet();
  const top = match.table.at(-1);
  const id = top ? `${match.no}-${top.seq}` : "";
  const seen = useRef(id);
  const missed = useRef(false);
  const mine = useRef<ReturnType<typeof inHand>>(null);
  const [laid, setLaid] = useState<Laid | null>(null);

  // Dibaca saat render, karena sesudahnya kartunya sudah tidak ada di tangan.
  if (top && top.seat === you && id !== seen.current) mine.current = inHand(root.current, top.combo!.cards);

  useEffect(() => {
    if (status !== "online") missed.current = true;
  }, [status]);

  useLayoutEffect(() => {
    const fresh = !missed.current && id !== seen.current;
    seen.current = id;
    missed.current = false;
    const pile = root.current?.querySelector(".pile");
    if (!fresh || !top || !pile) return;
    const own = top.seat === you;
    const seat = root.current!.querySelectorAll(".opponents .ring")[order.indexOf(top.seat)] ?? root.current!.querySelector(".mine .cards");
    const from = (own && mine.current) || (seat && middle(seat));
    if (!from) return;
    const to = middle(pile);
    const width = pile.querySelector<HTMLElement>(".play[data-depth='0'] .card")?.offsetWidth;
    const scale = !own ? 0.4 : mine.current && width ? mine.current.width / width : 1;
    setLaid({ seq: top.seq, seat: top.seat, x: from.x - to.x, y: from.y - to.y, scale });
  }, [match]);

  useEffect(() => {
    if (!laid) return;
    const t = setTimeout(() => setLaid(null), LAID_MS);
    return () => clearTimeout(t);
  }, [laid]);
  return laid;
}

/** from hanya untuk tutorial, yang mejanya tidak punya kursi lawan. */
export function Pile({ room, match, from, laid, children }: { room: Room; match: Match; from?: (seat: number) => CSSProperties; laid?: Laid | null; children?: ReactNode }) {
  const plays = match.table.slice(-3);
  const name = (seat: number) => (seat === room.you ? "Kamu" : room.seats[seat].name);
  const top = plays.at(-1);
  const cleared = match.recent.at(-1)?.kind === "clear";
  return (
    <section className="pile" aria-label="Kartu di meja">
      <div className="weave" aria-hidden="true" />
      {plays.map((p, i) => (
        <Play key={`${match.no}-${p.seq}`} event={p} depth={plays.length - 1 - i} fly={p.seq === laid?.seq} style={from?.(p.seat) ?? (laid ? ({ "--from-x": `${laid.x}px`, "--from-y": `${laid.y}px`, "--from-scale": laid.scale } as CSSProperties) : {})} />
      ))}
      <p className="caption">
        {top ? (
          <>
            <b>{name(top.seat)}</b> mengeluarkan {comboName(top.combo!.kind, top.combo!.cards.length).replace(/^[A-Z](?=[a-z])/, (l) => l.toLowerCase())}
          </>
        ) : match.deal ? null : match.started_by ? (
          <>
            <b>{name(match.turn)}</b> {STARTS[match.started_by]}
          </>
        ) : match.turn === room.you ? (
          <>{cleared ? "Semua pass. " : ""}Kamu membuka putaran</>
        ) : (
          <>
            {cleared ? "Semua pass. " : ""}
            {name(match.turn)} membuka putaran
          </>
        )}
      </p>
      {children}
    </section>
  );
}

function Play({ event, depth, fly, style }: { event: GameEvent; depth: number; fly: boolean; style: CSSProperties }) {
  const cards = event.combo!.cards;
  const tilt = ((event.seq * 37) % 9) - 4;
  return (
    <div className={`play ${fly ? "fly" : ""}`} data-depth={depth} style={{ ...style, "--tilt": `${tilt}deg`, "--n": cards.length } as CSSProperties}>
      {cards.map((c, i) => (
        <Card key={i} code={c} />
      ))}
    </div>
  );
}

/** classic: di Kain Merah, HP mendatar juga memakai baris kartu yang panjang. */
function useWide(classic: boolean) {
  const query = classic ? "(min-width: 760px), (max-height: 520px) and (min-width: 480px)" : "(min-width: 760px)";
  const [wide, set] = useState(() => matchMedia(query).matches);
  useEffect(() => {
    const m = matchMedia(query);
    const f = () => set(m.matches);
    f();
    m.addEventListener("change", f);
    return () => m.removeEventListener("change", f);
  }, [query]);
  return wide;
}

type Act = "play" | "pass" | "declare" | "draw";

/** Tempat langkah pemain dikirim: server room, atau pemeriksa tutorial. */
export interface Dealer {
  check: (cards: CardCode[]) => Promise<Reply>;
  act: (type: Act, cards?: CardCode[]) => Promise<boolean>;
  hint: () => Promise<Reply>;
}

function liveDealer(match: Match): Dealer {
  const turn = { match: match.no, seq: match.seq };
  return {
    check: (cards) => request("check", { cards }),
    act: (type, cards) => ask(type, { turn, ...(cards && { cards }) }),
    hint: () => request("hint"),
  };
}

const NUDGE_MS = 5000;

/**
 * Tombol Pass baru berkedip setelah pemain diam selama ini tanpa memilih kartu.
 * Kalau waktunya mepet, separuh sisanya saja.
 */
function useNudge(idle: boolean, turn: string, left: number | null): boolean {
  const [nudge, setNudge] = useState("");
  useEffect(() => {
    setNudge("");
    if (!idle) return;
    const t = setTimeout(() => setNudge(turn), left === null ? NUDGE_MS : Math.min(NUDGE_MS, left / 2));
    return () => clearTimeout(t);
  }, [idle, turn]);
  return idle && nudge === turn;
}

/** Kartu pemain dan tombolnya. children menggantikan tombol kalau diisi. */
export function Hand({
  room,
  match,
  receivedAt,
  dealer = liveDealer(match),
  blink = true,
  children,
}: {
  room: Room;
  match: Match;
  receivedAt: number;
  dealer?: Dealer;
  blink?: boolean; // tombol Pass berkedip kalau pemain lama diam
  children?: ReactNode;
}) {
  const { mine } = match;
  const myTurn = match.turn === room.you;
  const [picked, setPicked] = useState<string[]>([]); // lembar kartu, lihat copies
  const [bySuit, setBySuit] = useState(false);
  const [verdict, setVerdict] = useState<{ ok: boolean; text: string } | null>(null);
  const [acting, setBusy] = useState(false);
  const held = !!match.vote; // menunggu jawaban kocok ulang
  const busy = acting || held;
  const teras = useTheme() === "teras";
  const wide = useWide(!teras);
  const left = useTimeLeft(match, receivedAt);

  const nudge = useNudge(blink && myTurn && mine.can_pass && !match.answering && !busy && !picked.length, `${match.no}-${match.seq}`, left);
  const drawn = useDrawn(match, room.you);
  const hand = copies(sortHand(mine.hand, bySuit));
  const fresh = hand.findLast((c) => c.code === drawn)?.id;
  const chosen = hand.filter((c) => picked.includes(c.id));
  const key = chosen.map((c) => c.code).join();

  // Server yang memutuskan sah atau tidaknya pilihan, bukan tampilan ini.
  useEffect(() => {
    setVerdict(null);
    if (!key || !myTurn) return;
    let stale = false;
    dealer.check(key.split(",")).then((r) => {
      if (stale || r.code === "offline") return;
      setVerdict(r.ok ? { ok: true, text: comboName(r.kind!, key.split(",").length) } : { ok: false, text: r.message ?? "" });
    });
    return () => {
      stale = true;
    };
  }, [key, myTurn, match.seq]);

  async function act(type: Act, cards?: CardCode[]) {
    setBusy(true);
    const ok = await dealer.act(type, cards);
    setBusy(false);
    if (ok) setPicked([]);
  }
  async function hint() {
    const r = await dealer.hint();
    if (r.cards) setPicked(copies(r.cards).map((c) => c.id));
    else if (r.ok) setVerdict({ ok: true, text: r.declare ? "Keluarkan Kartu Jendral" : "Saran: pass dulu" });
  }

  // Kartu kembar: jelaskan kenapa tombol KARTU JENDRAL tidak muncul.
  const almost = room.rules.four_kind === "declare" && room.rules.four_suits && !mine.can_declare ? almostFour(mine.hand) : null;
  // Satuan hanya dilawan yang sejenis: sebutkan jenis yang dicari.
  const top = match.table.at(-1)?.combo;
  const suit = room.rules.single_suit && top?.kind === "single" && !isJoker(top.cards[0]) ? top.cards[0][1] : "";
  const joker = mine.playable.find(isJoker);
  const need = !suit ? "" : mine.playable.some((c) => !isJoker(c) && c[1] === suit) ? SIGNS[suit] : joker ? cardName(joker) : "";
  const run = top?.kind === "run" && room.rules.run_one_suit && room.rules.run_same_suit ? top.cards[0][1] : "";
  const needRun = run && mine.playable.some((c) => !isJoker(c) && c[1] === run) ? `seri ${SIGNS[run]}` : "";
  const rows = wide ? (hand.length > 20 ? 2 : 1) : hand.length > 20 ? 3 : hand.length > 9 ? 2 : 1;
  const perRow = Math.ceil(hand.length / rows);
  const seconds = left === null ? null : Math.ceil(left / 1000);
  const others = room.seats.some((s, i) => i !== room.you && !s.bot && s.connected);
  const answer = myTurn && !!match.answering;
  const reply = chosen.find((c) => isJoker(c.code))?.code ?? joker; // Joker yang dipilih, atau yang pertama
  const me = match.deal ? (match.deal.watch || !others ? " " : "Menunggu pemain lain…") : match.paused ? "Menunggu pemain lain tersambung lagi…" : match.answering && !myTurn ? `Menunggu jawaban ${room.seats[match.turn].name}` : match.places[room.you]
      ? `Kamu peringkat ${match.places[room.you]}. Giliran ${match.turn >= 0 ? room.seats[match.turn].name : ""}`
      : match.passed[room.you]
        ? "Kamu pass di putaran ini"
        : `${drew(match, room.you) ? `Kamu menarik ${drawn ? cardName(drawn) : "satu kartu"}. ` : ""}Giliran ${match.turn >= 0 ? room.seats[match.turn].name : ""}`;

  return (
    <section className={`mine ${myTurn ? "turn" : ""}`} aria-label="Kartumu">
      <div className="status" role="status">
        <Score seats={room.seats} seat={room.seats[room.you]} />
        <span className={`line ${almost ? "long" : ""}`}>
          {match.result ? "Permainan selesai" : held ? "Permainan berhenti sebentar" : children ? "Berhasil" : !myTurn ? me : answer ? "Balas KARTU JENDRAL dengan Joker?" : verdict ? <span className={verdict.ok ? "ok" : "no"}>{verdict.text}</span> : mine.opening ? `Mulai dengan ${cardName(mine.opening)}` : match.started_by ? "Mulai dengan kartu apa saja" : mine.playable.length === 0 ? "Tidak bisa melawan" : almost ? `Giliranmu. ${almost}` : need || needRun ? `Giliranmu, lawan dengan ${need || needRun}` : "Giliranmu"}
        </span>
        {myTurn && seconds !== null && <span className={`clock ${seconds <= 10 ? "low" : ""}`}>{seconds}</span>}
        <button className="link" onClick={() => setBySuit(!bySuit)}>
          Urut {bySuit ? "nilai" : "jenis"}
        </button>
      </div>

      <div className="cards" data-rows={rows}>
        {Array.from({ length: rows }, (_, r) => (
          <div className="row" key={r}>
            {hand.slice(r * perRow, (r + 1) * perRow).map(({ id, code }) => {
              const on = picked.includes(id);
              return (
                <button
                  key={id}
                  data-code={code}
                  className={`slot ${id === fresh ? "fresh" : ""}`}
                  aria-pressed={on}
                  aria-label={id === fresh ? `${cardName(code)}, baru ditarik` : cardName(code)}
                  disabled={!!match.result}
                  onClick={() => setPicked(on ? picked.filter((x) => x !== id) : [...picked, id])}
                >
                  <Card code={code} className={myTurn && !mine.playable.includes(code) ? "dim" : ""} />
                </button>
              );
            })}
          </div>
        ))}
      </div>

      <div className={`actions ${match.pile && !answer ? "four" : ""}`}>
        {children ?? (match.places[room.you] && !match.result ? (
          <p>Kartumu sudah habis. Permainan lanjut sampai tersisa satu yang kalah.</p>
        ) : answer ? (
          <div className="answer">
            <button disabled={busy} onClick={() => act("pass")}>
              Menyerah
            </button>
            <button className="primary" disabled={busy || !reply} onClick={() => act("play", [reply!])}>
              Balas dengan {reply ? cardName(reply) : "Joker"}
            </button>
          </div>
        ) : (
          <>
            {mine.can_declare && (
              <button className="declare" disabled={busy} onClick={() => act("declare")}>
                Keluarkan KARTU JENDRAL
              </button>
            )}
            <button className={[myTurn && mine.playable.length === 0 && "primary", nudge && "blink"].filter(Boolean).join(" ")} disabled={!mine.can_pass || busy} onClick={() => act("pass")}>
              Pass
            </button>
            <button disabled={!myTurn || busy} onClick={hint}>
              Saran
            </button>
            {!!match.pile && (
              <button disabled={!mine.can_draw || busy} onClick={() => act("draw")} aria-label={`Tarik satu kartu sisa, tinggal ${match.pile}`}>
                Tarik
                <small>sisa {match.pile}</small>
              </button>
            )}
            <button className="primary" disabled={!myTurn || busy || !chosen.length || verdict?.ok === false} onClick={() => act("play", chosen.map((c) => c.code))}>
              Keluarkan{teras && chosen.length > 1 && ` ${chosen.length} kartu`}
            </button>
          </>
        ))}
      </div>
    </section>
  );
}

function Result({ room, match }: { room: Room; match: Match }) {
  const { ranks } = match.result!;
  const winner = ranks.indexOf(1);
  const { won, by } = standing(match, room.rules, room.you);
  const me = room.seats[room.you];
  const waiting = room.seats.filter((s) => !s.bot && !s.left && s.connected && !s.wants_next && s !== me);
  return (
    <Dialog
      title={won ? "Kamu menang!" : `${room.seats[winner].name} menang`}
      footer={
        <>
          <button onClick={() => ask("leave")}>Keluar</button>
          {room.mode !== "practice" && room.you === room.host && <button onClick={() => ask("lobby")}>Ke room</button>}
          <button className="primary" disabled={me.wants_next} onClick={() => ask("rematch")}>
            {me.wants_next ? "Menunggu…" : room.permanent ? "Siap main lagi" : "Main lagi"}
          </button>
        </>
      }
    >
      <p>{by >= 0 ? `${by === room.you ? "Kamu" : room.seats[by].name} mengeluarkan KARTU JENDRAL. Semua yang masih memegang kartu kalah.` : won ? "Kartumu habis lebih dulu." : "Kartunya habis lebih dulu."}</p>
      <Standings room={room} match={match} />
      {me.wants_next && waiting.length > 0 && <p className="quiet">Menunggu {waiting.map((s) => s.name).join(", ")}</p>}
    </Dialog>
  );
}

/** Peringkat semua pemain di akhir permainan. */
export function Standings({ room, match }: { room: Room; match: Match }) {
  const { ranks } = match.result!;
  const order = ranks.map((_, i) => i).sort((a, b) => ranks[a] - ranks[b]);
  const { by } = standing(match, room.rules, 0);
  return (
    <>
      <ol className="standings">
        {order.map((i) => {
          const end = standing(match, room.rules, i);
          const result = [i === by ? "KARTU JENDRAL" : end.lost && "Kalah", match.counts[i] > 0 && i !== by && `sisa ${match.counts[i]} kartu`].filter(Boolean).join(", ");
          return (
            <li key={room.seats[i].id} className={i === room.you ? "you" : ""}>
              <span className="rank">{by >= 0 && end.lost ? "" : ranks[i]}</span>
              <Avatar id={room.seats[i].avatar} />
              <b>{room.seats[i].name}</b>
              <span>{room.seats[i].left ? "Keluar" : room.seats[i].wants_next ? "Siap main lagi" : result}</span>
              <Score seats={room.seats} seat={room.seats[i]} />
            </li>
          );
        })}
      </ol>
      {room.rules.show_score && <p className="quiet">★ skor: jumlah menang di room ini</p>}
    </>
  );
}
