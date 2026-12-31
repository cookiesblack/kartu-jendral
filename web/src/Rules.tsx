import { useMemo } from "react";
import { Card } from "./Card";
import { setGuide, useNet } from "./net";
import { Dialog } from "./ui";
import type { RulesConfig } from "./types";

const suitNames: Record<string, string> = { C: "keriting", D: "wajik", H: "hati", S: "sekop" };

/** Penjelasan aturan dalam lembar, untuk dibuka dari room. */
export function HowToPlay({ rules, onClose }: { rules: RulesConfig; onClose: () => void }) {
  return (
    <Dialog title="Cara main" onClose={onClose}>
      <HowTo rules={rules} onClose={onClose} />
    </Dialog>
  );
}

/** Penjelasan aturan, disusun dari pengaturan yang sedang berlaku. */
export function HowTo({ rules, onClose }: { rules: RulesConfig; onClose?: () => void }) {
  const net = useNet();
  const combos = [
    { show: true, name: "Satuan", cards: ["8H"], note: rules.single_suit ? "Dikalahkan jenis yang sama dan lebih tinggi, misalnya 10♥." : "Satu kartu." },
    { show: rules.allow_pairs, name: "Pasangan", cards: ["8H", "8S"], note: "Dua kartu bernilai sama." },
    { show: rules.allow_triples, name: "Tiga sama", cards: ["8H", "8S", "8C"], note: "Jenisnya bebas. Dikalahkan tiga sama yang lebih tinggi." },
    {
      show: rules.allow_full,
      name: "Tiga sama + pasangan",
      cards: ["8H", "8S", "8C", "5D", "5C"],
      note: "Pasangannya harus lebih rendah. Hanya 333 yang boleh membawa pasangan lebih tinggi, misalnya 333+KK. Dikalahkan bentuk yang sama dengan tiga sama yang lebih tinggi.",
    },
    {
      show: rules.allow_runs,
      name: "Seri",
      cards: rules.run_one_suit ? ["6H", "7H", "8H"] : ["6C", "7D", "8H"],
      note: `Minimal ${rules.run_min} kartu berurutan, ${rules.run_one_suit ? "harus satu jenis" : "jenisnya bebas"}.${rules.run_one_suit && rules.run_same_suit ? " Dikalahkan seri sejenis yang lebih tinggi." : ""} Kartu 2 ${rules.run_with_two ? "boleh" : "tidak"} ikut.`,
    },
  ].filter((c) => c.show);

  const kind = rules.four_suits ? "Empat kartu bernilai sama dengan simbol lengkap ♣ ♦ ♥ ♠" : "Empat kartu bernilai sama";
  const four = {
    declare: `${kind} adalah KARTU JENDRAL. Keluarkan saat giliranmu: permainan selesai, kamu menang, dan semua yang masih memegang kartu kalah.${rules.end_mode === "rank_all" ? " Kalau sudah ada yang habis lebih dulu, ia tetap di peringkatnya dan kamu di peringkat berikutnya." : ""}`,
    instant: `${kind} adalah KARTU JENDRAL. Siapa yang mendapatkannya langsung menang begitu kartu selesai dibagikan, dan semua yang lain kalah.`,
    bomb: `${kind} mengalahkan apa pun di meja, termasuk Joker.`,
    off: "Empat kartu bernilai sama tidak punya arti khusus.",
  }[rules.four_kind];
  const when = {
    anytime: "",
    lead: " Hanya boleh saat kamu membuka putaran.",
    vs_single: " Hanya boleh saat melawan kartu satuan.",
    vs_joker: rules.jokers
      ? " Hanya boleh untuk membunuh Joker yang baru dikeluarkan lawan."
      : " Hanya boleh untuk membunuh Joker, jadi di room tanpa Joker ini tidak bisa keluar.",
  }[rules.four_when];

  const answers = jokerAnswers(rules) === "" && rules.joker_answers;

  return (
    <div className="howto">
      {net.room?.status !== "playing" && (
        <div className="guides">
          <button className="primary" onClick={() => (onClose?.(), setGuide("tutorial"))}>
            Mulai tutorial
          </button>
          <button onClick={() => (onClose?.(), setGuide("intro"))}>Lihat pengenalan</button>
        </div>
      )}
      <p>
        Habiskan kartumu lebih dulu dari yang lain.{" "}
        {rules.max_hand
          ? `Setiap pemain mendapat paling banyak ${rules.max_hand} kartu.`
          : `Semua kartu dibagi habis, paling banyak ${MAX_HAND} per pemain.`}
      </p>

      <h3>Urutan kartu</h3>
      <div className="ladder" aria-label="Dari terendah: 3 sampai 10, J, Q, K, A, 2, lalu Joker">
        {["3C", "TD", "JS", "KH", "AS", "2D", ...(rules.jokers > 1 ? ["JB"] : []), ...(rules.jokers > 0 ? ["JR"] : [])].map((c) => (
          <Card key={c} code={c} className="small" />
        ))}
      </div>
      <p>
        Dari kiri paling rendah. Angka 2 di atas A
        {rules.jokers > 0 && ", dan Joker di atas 2"}
        {rules.jokers > 1 && !rules.joker_color && rules.joker_order === "red_high" && ". Joker merah mengalahkan Joker hitam"}.{" "}
        {rules.suits_matter
          ? `Kalau nilainya sama, jenis yang menentukan: ${[...rules.suit_order].map((s) => suitNames[s]).join(", ")}, dari yang terendah.`
          : "Nilai yang sama tidak bisa saling mengalahkan."}
      </p>

      {rules.packs > 1 && (
        <p>
          Room ini memakai {rules.packs} pack, jadi ada kartu kembar. Kartu yang sama persis tidak bisa saling mengalahkan,
          tapi boleh digabung menjadi tiga sama{rules.four_kind !== "off" && !rules.four_suits && " atau empat sama"}.
        </p>
      )}

      <h3>Yang boleh dikeluarkan</h3>
      {!rules.allow_pairs && rules.allow_full && <p>Pasangan saja tidak boleh, harus menyertai tiga kartu sama.</p>}
      <ul className="combos">
        {combos.map((c) => (
          <li key={c.name}>
            <span className="fan">
              {c.cards.map((x) => (
                <Card key={x} code={x} className="small" />
              ))}
            </span>
            <span>
              <b>{c.name}</b>
              {c.note}
            </span>
          </li>
        ))}
      </ul>

      <h3>Giliran</h3>
      <ul className="plain">
        <li>
          {rules.next_starter === "opening_card" ? "Pemegang 3 keriting mulai" : "Di permainan pertama, pemegang 3 keriting mulai"}{rules.opening_must_play && ", dan kartu itu harus ikut di langkah pertama"}. Kalau 3
          keriting tidak terbagi, pemegang kartu terendah yang mulai.
          {rules.packs > 1 &&
            (rules.opening_tie === "most"
              ? " Kalau dipegang beberapa orang, yang punya paling banyak mulai."
              : " Kalau dipegang beberapa orang, yang menerimanya lebih dulu mulai.")}
        </li>
        {rules.next_starter !== "opening_card" && (
          <li>
            Di permainan berikutnya, {rules.next_starter === "winner" ? "pemenang" : "yang kalah"} mulai duluan, bebas dengan kartu apa saja.
            Kalau orangnya sudah keluar, kembali ke pemegang 3 keriting.
          </li>
        )}
        <li>
          Lawan kartu di meja dengan bentuk yang sama
          {rules.allow_runs && !rules.run_longer_beats && " dan jumlah yang sama"}, tapi lebih tinggi.
          {rules.single_suit && " Kartu satuan juga harus sejenis: 3♠ hanya bisa dilawan 4♠ ke atas."}
          {rules.jokers > 0 &&
            (rules.joker_beats === "any" ? " Satu Joker boleh melawan bentuk apa pun." : ` Joker hanya melawan kartu satuan${rules.joker_color ? "" : ", jenis apa pun"}.`)}
          {rules.jokers > 0 &&
            rules.joker_color &&
            ` ${rules.joker_beats === "any" ? "Untuk kartu satuan harus sewarna: " : ""}Joker merah melawan ♦ dan ♥${rules.jokers > 1 ? ", Joker hitam ♣ dan ♠. Keduanya tidak saling mengalahkan" : ""}.`}
        </li>
        <li>
          {rules.pass_rule === "free" ? "Boleh pass kapan saja" : "Pass hanya boleh kalau tidak punya kartu yang bisa melawan"},
          kecuali saat membuka putaran.
          {rules.pass_locks ? " Yang pass menunggu sampai putaran berikutnya." : " Yang pass boleh ikut lagi saat gilirannya datang."}
        </li>
        {rules.draw_leftover && drawable(rules) > 0 && (
          <li>
            Kalau ada kartu sisa yang tidak dibagikan, kamu boleh menekan "Tarik" sebagai ganti mengeluarkan kartu. Kartunya baru bisa dipakai di
            giliran berikutnya. Kamu masih ikut di putaran itu, kecuali kalau tidak ada lagi pemain lain yang bisa melawan: putarannya selesai. Kalau
            kamu yang membuka putaran, pemain berikutnya yang membuka. Kartu di tangan paling banyak 27.
          </li>
        )}
        <li>Kalau semua lawan pass, meja dibersihkan dan pemain terakhir bebas membuka putaran baru dengan bentuk apa pun di atas.</li>
      </ul>

      <h3>Kartu Jendral</h3>
      <p>
        {four}
        {rules.four_kind === "declare" && when}
        {answers && " Kalau yang dibunuh adalah Joker dan pemiliknya masih punya Joker lain, ia boleh membalas dengan Joker itu, warna apa saja. KARTU JENDRAL-nya kalah, permainan lanjut, dan Joker balasan jadi kartu di meja. Kalau ia menyerah atau waktunya habis, KARTU JENDRAL menang."}
        {rules.packs > 1 && rules.four_kind !== "off" && rules.four_suits && " Kartu kembar tidak dihitung, jadi 7♣ 7♣ 7♦ 7♥ belum cukup."}
      </p>

      <h3>Kocok ulang</h3>
      <p>
        Di tengah permainan, siapa pun boleh menekan "Kocok ulang" di atas meja. Kalau semua pemain setuju dalam 20 detik,
        permainan itu batal tanpa pemenang dan kartunya dibagi lagi. Satu saja menolak, permainan lanjut. Komputer selalu setuju.
      </p>

      <h3>Akhir permainan</h3>
      <p>
        {rules.end_mode === "first_out"
          ? "Begitu ada yang kartunya habis, permainan selesai. Yang lain diurutkan dari sisa kartu paling sedikit."
          : "Yang pertama habis kartunya menang. Yang lain lanjut bermain untuk peringkat berikutnya, sampai tersisa satu pemain yang kalah."}
      </p>
    </div>
  );
}

type Field = {
  [K in keyof RulesConfig]: {
    key: K;
    label: string;
    options: { value: RulesConfig[K]; text: string }[];
    show?: (r: RulesConfig) => boolean;
  };
}[keyof RulesConfig];

const yesNo = (yes: string, no: string) => [
  { value: true, text: yes },
  { value: false, text: no },
];

/** Kenapa balasan Joker tidak akan pernah terjadi, atau "" kalau bisa. */
function jokerAnswers(r: RulesConfig): string {
  if (r.four_kind !== "declare") return "KARTU JENDRAL di room ini tidak dikeluarkan pada giliran";
  if (r.four_when === "lead") return "KARTU JENDRAL di room ini hanya keluar saat membuka putaran, bukan melawan Joker";
  if (r.jokers * (r.jokers_each ? r.packs : 1) < 2) return "butuh minimal dua Joker";
  return "";
}

/** Jumlah pemain terbanyak yang masih menyisakan kartu, atau 0 kalau selalu habis dibagi. */
function drawable(r: RulesConfig): number {
  const deck = 52 * r.packs + r.jokers * (r.jokers_each ? r.packs : 1);
  let n = r.max_players;
  while (n >= r.min_players && n * (r.max_hand || 27) >= deck) n--;
  return n >= r.min_players ? n : 0;
}

export const PACKS = [1, 2, 3, 4];
const MAX_HAND = 27; // batas server, lihat HardMaxHand

/** Peluang ada pemain yang langsung menerima KARTU JENDRAL, dari pembagian acak. */
function jendralChance(r: RulesConfig): number {
  // Kartu ditulis sebagai angka: sisa bagi 4 adalah jenisnya, 13 ke atas Joker.
  const deck: number[] = [];
  for (let p = 0; p < r.packs; p++) {
    for (let c = 0; c < 52; c++) deck.push(c);
    if (!p || r.jokers_each) for (let j = 0; j < r.jokers; j++) deck.push(52 + j);
  }
  const players = r.max_players;
  const dealt = Math.min(deck.length, players * (r.max_hand || MAX_HAND));
  const rounds = 1000;
  let seed = 7;
  const random = (n: number) => {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0;
    return Math.floor((seed / 2 ** 32) * n);
  };
  let hits = 0;
  for (let i = 0; i < rounds; i++) {
    const count = new Uint8Array(players * 14);
    const suits = new Uint8Array(players * 14);
    for (let k = 0; k < dealt; k++) {
      const x = k + random(deck.length - k);
      const c = deck[x];
      deck[x] = deck[k];
      deck[k] = c;
      const at = (k % players) * 14 + (c >> 2);
      count[at]++;
      suits[at] |= 1 << (c & 3);
    }
    if (count.some((n, at) => at % 14 < 13 && n >= 4 && (!r.four_suits || suits[at] === 15))) hits++;
  }
  return hits / rounds;
}

/** Muncul hanya kalau gabungan aturannya membuat permainan hampir selalu langsung selesai. */
export function JendralWarning({ rules }: { rules: RulesConfig }) {
  const { packs, jokers, jokers_each, max_players, max_hand, four_suits, four_kind, four_when } = rules;
  const chance = useMemo(
    () => (four_kind === "instant" || (four_kind === "declare" && four_when === "anytime") ? jendralChance(rules) : 0),
    [packs, jokers, jokers_each, max_players, max_hand, four_suits, four_kind, four_when],
  );
  if (chance < 0.7) return null;
  return (
    <p className="warning" role="status">
      Dengan {max_players} pemain, {chance > 0.95 ? "hampir semua" : `sekitar ${Math.round(chance * 20) * 5}%`} permainan
      langsung selesai karena ada yang menerima KARTU JENDRAL. Supaya lebih lama, kurangi kartu per pemain
      {packs > 1 && !four_suits && " atau wajibkan empat simbol lengkap"} di aturan room.
    </p>
  );
}

const groups: { title: string; fields: Field[] }[] = [
  {
    title: "Meja",
    fields: [
      { key: "packs", label: "Jumlah pack kartu", options: PACKS.map((n) => ({ value: n, text: `${n}` })) },
      { key: "max_players", label: "Pemain paling banyak", options: [2, 3, 4, 5, 6].map((n) => ({ value: n, text: `${n}` })) },
      {
        key: "max_hand",
        label: "Kartu per pemain",
        options: [
          { value: 0, text: "Dibagi habis (maks. 27)" },
          { value: 18, text: "Maks. 18" },
          { value: 13, text: "Maks. 13" },
          { value: 7, text: "Maks. 7" },
        ],
      },
      {
        key: "turn_seconds",
        label: "Waktu per giliran",
        options: [
          { value: 15, text: "15 detik" },
          { value: 30, text: "30 detik" },
          { value: 60, text: "60 detik" },
          { value: 0, text: "Bebas" },
        ],
      },
      { key: "draw_leftover", label: "Tarik kartu sisa saat giliran", options: yesNo("Boleh", "Tidak") },
      { key: "show_score", label: "Skor pemain (jumlah menang)", options: yesNo("Tampilkan", "Sembunyikan") },
      { key: "watchable", label: "Boleh ditonton orang lain", options: yesNo("Boleh", "Tidak") }, // hanya room publik
    ],
  },
  {
    title: "Kekuatan kartu",
    fields: [
      { key: "jokers", label: "Joker di tiap pack", options: [0, 1, 2].map((n) => ({ value: n, text: `${n}` })) },
      {
        key: "jokers_each",
        label: "Joker dari pack tambahan",
        show: (r) => r.packs > 1 && r.jokers > 0,
        options: yesNo("Ikut dipakai", "Satu pack saja"),
      },
      {
        key: "joker_color",
        label: "Joker melawan satuan",
        show: (r) => r.jokers > 0,
        options: yesNo("Yang sewarna", "Warna apa pun"),
      },
      {
        key: "joker_order",
        label: "Joker merah dan hitam",
        show: (r) => r.jokers === 2 && !r.joker_color,
        options: [
          { value: "red_high", text: "Merah lebih tinggi" },
          { value: "equal", text: "Sama kuat" },
        ],
      },
      {
        key: "joker_beats",
        label: "Joker bisa melawan",
        show: (r) => r.jokers > 0,
        options: [
          { value: "single", text: "Satuan saja" },
          { value: "any", text: "Apa pun" },
        ],
      },
      { key: "single_suit", label: "Kartu satuan dilawan", options: yesNo("Jenis yang sama", "Jenis apa pun") },
      { key: "suits_matter", label: "Kalau nilainya sama", options: yesNo("Jenis menentukan", "Tidak bisa melawan") },
    ],
  },
  {
    title: "Yang boleh dikeluarkan",
    fields: [
      { key: "allow_pairs", label: "Pasangan saja", options: yesNo("Boleh", "Tidak") },
      { key: "allow_triples", label: "Tiga sama", options: yesNo("Boleh", "Tidak") },
      { key: "allow_full", label: "Tiga sama + pasangan", options: yesNo("Boleh", "Tidak") },
      { key: "allow_runs", label: "Seri", options: yesNo("Boleh", "Tidak") },
      {
        key: "run_min",
        label: "Panjang seri minimal",
        show: (r) => r.allow_runs,
        options: [3, 4, 5].map((n) => ({ value: n, text: `${n} kartu` })),
      },
      { key: "run_with_two", label: "Kartu 2 ikut seri", show: (r) => r.allow_runs, options: yesNo("Boleh", "Tidak") },
      { key: "run_longer_beats", label: "Seri lebih panjang", show: (r) => r.allow_runs, options: yesNo("Mengalahkan yang pendek", "Harus sama panjang") },
      { key: "run_one_suit", label: "Jenis kartu di seri", show: (r) => r.allow_runs, options: yesNo("Harus sama", "Boleh campur") },
      { key: "run_same_suit", label: "Seri dilawan", show: (r) => r.allow_runs && r.run_one_suit, options: yesNo("Seri sejenis", "Seri jenis apa pun") },
      { key: "flush_run_higher", label: "Seri satu jenis", show: (r) => r.allow_runs && !r.run_one_suit, options: yesNo("Di atas seri biasa", "Sama saja") },
    ],
  },
  {
    title: "Giliran dan menang",
    fields: [
      {
        key: "pass_rule",
        label: "Pass",
        options: [
          { value: "free", text: "Kapan saja" },
          { value: "stuck", text: "Kalau tidak bisa melawan" },
        ],
      },
      { key: "pass_locks", label: "Setelah pass", options: yesNo("Tunggu putaran baru", "Boleh ikut lagi") },
      {
        key: "four_kind",
        label: "Empat kartu sama (Jendral)",
        options: [
          { value: "declare", text: "Dikeluarkan, yang lain kalah" },
          { value: "instant", text: "Menang saat dibagikan" },
          { value: "bomb", text: "Mengalahkan apa pun" },
          { value: "off", text: "Tidak khusus" },
        ],
      },
      {
        key: "four_when",
        label: "Kapan Jendral boleh keluar",
        show: (r) => r.four_kind === "declare",
        options: [
          { value: "vs_joker", text: "Saat membunuh Joker" },
          { value: "anytime", text: "Setiap giliran sendiri" },
          { value: "lead", text: "Saat membuka putaran" },
          { value: "vs_single", text: "Saat melawan satuan" },
        ],
      },
      {
        key: "joker_answers",
        label: "Joker bisa membalas KARTU JENDRAL",
        show: (r) => r.four_kind === "declare",
        options: yesNo("Bisa", "Tidak"),
      },
      {
        key: "four_suits",
        label: "Simbol empat kartu sama",
        show: (r) => r.packs > 1 && r.four_kind !== "off",
        options: [
          { value: true, text: "Harus lengkap ♣ ♦ ♥ ♠" },
          { value: false, text: "Boleh kembar" },
        ],
      },
      {
        key: "end_mode",
        label: "Permainan selesai",
        options: [
          { value: "rank_all", text: "Saat tersisa satu yang kalah" },
          { value: "first_out", text: "Saat ada pemenang" },
        ],
      },
      {
        key: "opening_tie",
        label: "Kalau 3 keriting dipegang beberapa orang",
        show: (r) => r.packs > 1,
        options: [
          { value: "first_dealt", text: "Yang menerima lebih dulu" },
          { value: "most", text: "Yang punya paling banyak" },
        ],
      },
      {
        key: "next_starter",
        label: "Permainan berikutnya dimulai oleh",
        options: [
          { value: "winner", text: "Pemenang" },
          { value: "opening_card", text: "Pemegang 3 keriting" },
          { value: "loser", text: "Yang kalah" },
        ],
      },
    ],
  },
];

export function RulesForm({ value, open, onChange }: { value: RulesConfig; open: boolean; onChange: (r: RulesConfig) => void }) {
  return (
    <div className="rules-form">
      <JendralWarning rules={value} />
      {value.jokers === 0 && value.four_kind === "declare" && value.four_when === "vs_joker" && (
        <p className="warning" role="status">
          Room ini tanpa Joker, jadi KARTU JENDRAL tidak akan pernah bisa keluar.
        </p>
      )}
      {value.joker_answers && value.four_kind === "declare" && jokerAnswers(value) && (
        <p className="warning" role="status">
          Joker tidak akan bisa membalas KARTU JENDRAL: {jokerAnswers(value)}.
        </p>
      )}
      {value.draw_leftover && drawable(value) < value.max_players && (
        <p className="warning" role="status">
          {drawable(value)
            ? `Kartu sisa hanya ada kalau pemainnya paling banyak ${drawable(value)}.`
            : 'Kartunya selalu habis dibagi, jadi tidak ada yang bisa ditarik. Batasi dulu "Kartu per pemain".'}
        </p>
      )}
      {groups.map((g) => (
        <fieldset key={g.title}>
          <legend>{g.title}</legend>
          {g.fields
            .filter((f) => (!f.show || f.show(value)) && (open || f.key !== "watchable"))
            .map((f) => (
              <div className="field" key={f.key} role="radiogroup" aria-label={f.label}>
                <span>{f.label}</span>
                <div className="choices">
                  {f.options.map((o) => (
                    <button
                      type="button"
                      key={String(o.value)}
                      role="radio"
                      aria-checked={value[f.key] === o.value}
                      onClick={() => onChange({ ...value, [f.key]: o.value })}
                    >
                      {o.text}
                    </button>
                  ))}
                </div>
              </div>
            ))}
        </fieldset>
      ))}
    </div>
  );
}
