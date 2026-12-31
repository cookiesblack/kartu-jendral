import { useEffect, useState, type CSSProperties, type ReactNode } from "react";
import { Card } from "./Card";
import { Finale } from "./Finale";
import { dismissNotice, loadLessons, loadPresets, notify, playEasy, setGuide, tryLesson, useNet } from "./net";
import { sounds } from "./sound";
import { Hand, Pile, type Dealer } from "./Table";
import type { CardCode, GameEvent, Lesson, Match, Room, RulesConfig } from "./types";
import { useTheme } from "./theme";
import { SoundToggle } from "./ui";

function Fan({ cards }: { cards: CardCode[] }) {
  return (
    <div className="art" aria-hidden="true">
      {cards.map((c, i) => (
        <span key={c} style={{ "--i": i - (cards.length - 1) / 2 } as CSSProperties}>
          <Card code={c} />
        </span>
      ))}
    </div>
  );
}

const PAGES: { cards: CardCode[]; title: string; text: string | ((r?: RulesConfig) => string); needs?: (r: RulesConfig) => boolean }[] = [
  {
    cards: ["JD", "QS", "KH", "JR"],
    title: "Selamat datang di Jendral",
    text: "Permainan kartu asal Manado, Sulawesi Utara, yang sekarang bisa dimainkan di HP dan komputer.",
  },
  {
    cards: ["3C", "8D", "KS", "2H"],
    title: "Habiskan kartumu duluan",
    text: (r) => `Lawan kartu di meja dengan yang ${r?.single_suit ? "sejenis dan " : ""}lebih tinggi. Siapa yang kartunya habis lebih dulu, dia yang menang${r?.end_mode === "rank_all" ? ", dan yang lain lanjut sampai tersisa satu yang kalah" : ""}.`,
  },
  {
    cards: ["QC", "QD", "QH", "QS"],
    title: "Awas KARTU JENDRAL",
    text: (r) =>
      `Empat kartu sama dengan simbol lengkap${r?.four_when === "vs_joker" ? ", hanya untuk membunuh Joker di meja" : ""}. Begitu keluar, permainan selesai: pemiliknya menang dan semua yang masih memegang kartu kalah.`,
    needs: (r) => r.four_kind === "declare" && (r.four_when !== "vs_joker" || r.jokers > 0),
  },
  {
    cards: ["AC", "AD", "AH"],
    title: "Main dengan siapa saja",
    text: "Lawan komputer, ajak teman lewat kode room, atau cari lawan di room publik. Mau belajar dulu sebentar?",
  },
];

/** Pengenalan singkat, muncul sekali setelah ketentuan disetujui. */
export function Intro() {
  const rules = useRules();
  const [at, setAt] = useState(0);
  const pages = PAGES.filter((p) => !rules || !p.needs || p.needs(rules));
  const page = pages[Math.min(at, pages.length - 1)];
  const last = at >= pages.length - 1;
  return (
    <main className="intro">
      <nav>
        <button className="link" onClick={() => setGuide("")}>
          Lewati
        </button>
      </nav>
      <section className="page" key={at}>
        <Fan cards={page.cards} />
        <h1>{page.title}</h1>
        <p>{typeof page.text === "string" ? page.text : page.text(rules)}</p>
      </section>
      <footer>
        <Dots at={at} of={pages.length} />
        {last ? (
          <>
            <button className="primary" onClick={() => setGuide("tutorial")}>
              Mulai tutorial
            </button>
            <button onClick={() => setGuide("")}>Nanti saja</button>
          </>
        ) : (
          <button className="primary" onClick={() => setAt(at + 1)}>
            Lanjut
          </button>
        )}
      </footer>
    </main>
  );
}

function Dots({ at, of }: { at: number; of: number }) {
  return (
    <div className="dots" role="img" aria-label={`Bagian ${at + 1} dari ${of}`}>
      {Array.from({ length: of }, (_, i) => (
        <i key={i} className={i === at ? "on" : ""} />
      ))}
    </div>
  );
}

export function useRules(onError: (e: Error) => void = () => {}) {
  const [rules, setRules] = useState<RulesConfig>();
  useEffect(() => {
    loadPresets().then((p) => setRules(p[0]?.config), onError);
  }, []);
  return rules;
}

/** Tutorial dengan kartu yang sudah diatur. Setiap langkah diperiksa server. */
export function Tutorial() {
  const rules = useRules();
  const [lessons, setLessons] = useState<Lesson[] | null>(null);
  const [failed, setFailed] = useState("");
  const [at, setAt] = useState(0);
  const load = () => {
    setFailed("");
    loadLessons().then(setLessons, (e) => setFailed(e.message));
  };
  useEffect(load, []);

  if (!lessons || !rules) {
    return (
      <Closing title="Tutorial" text={failed || "Menyiapkan kartu…"}>
        {failed && (
          <button className="primary" onClick={load}>
            Coba lagi
          </button>
        )}
        <button onClick={() => setGuide("")}>Kembali</button>
      </Closing>
    );
  }
  if (at >= lessons.length) return <Finished onRepeat={() => setAt(0)} />;
  return <Practice key={at} lesson={lessons[at]} rules={rules} at={at} of={lessons.length} onNext={() => setAt(at + 1)} />;
}

function Closing({ title, text, children, cards = ["KC", "AH", "2S", "JR"] }: { title: string; text: string; children: ReactNode; cards?: CardCode[] }) {
  return (
    <main className="intro">
      <nav />
      <section className="page">
        <Fan cards={cards} />
        <h1>{title}</h1>
        <p>{text}</p>
      </section>
      <footer>{children}</footer>
    </main>
  );
}

function Finished({ onRepeat }: { onRepeat: () => void }) {
  const { room } = useNet();
  const classic = useTheme() === "merah";
  return (
    <Closing title="Kamu siap main!" text={`Cara mainnya bisa dibuka lagi kapan saja lewat ${classic ? "tanda tanya di atas" : "menu Cara main"}.`}>
      {room ? (
        <button className="primary" onClick={() => setGuide("")}>
          Kembali ke room
        </button>
      ) : (
        <>
          <button className="primary" onClick={playEasy}>
            Lawan komputer, tingkat mudah
          </button>
          <button onClick={() => setGuide("")}>Ke beranda</button>
        </>
      )}
      <button className="link" onClick={onRepeat}>
        Ulangi tutorial
      </button>
    </Closing>
  );
}

const seat = (id: number, name: string) => ({ id, name, avatar: "anoa", bot: id > 0, connected: true, left: false, wants_next: false });

function Practice({ lesson, rules, at, of, onNext }: { lesson: Lesson; rules: RulesConfig; at: number; of: number; onNext: () => void }) {
  const [played, setPlayed] = useState<{ cards: CardCode[]; kind?: GameEvent["kind"] } | null>(null);
  const [party, setParty] = useState(false);
  const jendral = played?.kind === "declare";

  const table: GameEvent[] = lesson.table ? [{ seq: 1, kind: "play", seat: 1, combo: lesson.table }] : [];
  const [mine, setMine] = useState<GameEvent | null>(null);
  if (mine) table.push(mine);
  const room: Room = { code: "", mode: "practice", status: "playing", rules, locked: false, you: 0, host: 0, seats: [seat(0, "Kamu"), seat(1, "Utu")] };
  const match: Match = {
    no: at + 1,
    seq: played ? 2 : 1,
    turn: played ? -1 : 0,
    time_left_ms: 0,
    counts: [lesson.hand.length - (played?.cards.length ?? 0), 5],
    passed: [false, false],
    places: [0, 0],
    table,
    recent: [],
    mine: {
      hand: lesson.hand.filter((c) => !played?.cards.includes(c)),
      playable: lesson.playable,
      opening: lesson.opening,
      can_pass: !played && lesson.can_pass,
      can_declare: !played && lesson.can_declare,
    },
    ...(jendral && { result: { reason: "four_kind" as const, ranks: [1, 2] } }),
  };

  const offline = (e: Error) => ({ id: 0, ok: false, message: e.message });
  const dealer: Dealer = {
    // Langkah yang sah tapi bukan yang dilatih ikut ditahan, dengan alasannya.
    check: (cards) => tryLesson(lesson.id, { cards }).then((v) => ({ id: 0, ok: v.done, kind: v.kind, message: v.message }), offline),
    hint: async () => ({ id: 0, ok: true, cards: lesson.solution.cards?.length ? lesson.solution.cards : undefined }),
    act: async (type, cards) => {
      try {
        const v = await tryLesson(lesson.id, type === "declare" ? { declare: true } : { cards });
        if (!v.done) {
          notify(v.message ?? "Coba lagi.");
          return false;
        }
        dismissNotice(); // teguran untuk langkah sebelumnya sudah basi
        const four = v.kind === "four";
        const out = four ? lesson.solution.cards! : (cards ?? []);
        if (out.length) {
          setMine({ seq: 2, kind: four ? "declare" : "play", seat: 0, combo: { kind: v.kind!, cards: out } });
          sounds.play();
        } else sounds.pass();
        setPlayed({ cards: out, kind: four ? "declare" : type });
        if (four) setTimeout(() => setParty(true), 900);
        return true;
      } catch (e) {
        notify((e as Error).message);
        return false;
      }
    },
  };

  return (
    <main className="table tutorial">
      <nav>
        <button className="link" onClick={() => setGuide("")}>
          Lewati
        </button>
        <span className="spacer">
          Tutorial {at + 1}/{of}
        </span>
        <SoundToggle />
      </nav>
      <section className={`coach ${played ? "done" : ""}`} aria-live="polite">
        <h2>{played ? "Betul!" : lesson.title}</h2>
        <p>{played ? lesson.done : lesson.text}</p>
        {!played && lesson.note && <small>{lesson.note}</small>}
      </section>
      <Pile room={room} match={match} from={(s) => ({ "--from-x": "0", "--from-y": s === 0 ? "32vh" : "-26vh" }) as CSSProperties} />
      <Hand room={room} match={match} receivedAt={0} dealer={dealer} blink={!lesson.solution.cards?.length}>
        {played && (
          <button className="primary next" onClick={onNext} autoFocus>
            {at + 1 === of ? "Selesai" : "Lanjut"}
          </button>
        )}
      </Hand>
      {party && <Finale room={room} match={match} onDone={() => setParty(false)} />}
    </main>
  );
}
