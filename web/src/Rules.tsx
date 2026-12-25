import { Card } from "./Card";
import { Dialog } from "./ui";
import type { RulesConfig } from "./types";

const suitNames: Record<string, string> = { C: "keriting", D: "wajik", H: "hati", S: "sekop" };

/** Penjelasan aturan, disusun dari pengaturan yang sedang berlaku. */
export function HowToPlay({ rules, onClose }: { rules: RulesConfig; onClose: () => void }) {
  const combos = [
    { show: true, name: "Satuan", cards: ["8H"], note: "Satu kartu." },
    { show: rules.allow_pairs, name: "Pasangan", cards: ["8H", "8S"], note: "Dua kartu bernilai sama." },
    { show: rules.allow_triples, name: "Tiga sama", cards: ["8H", "8S", "8C"], note: "Dikalahkan tiga sama yang lebih tinggi." },
    {
      show: rules.allow_full,
      name: "Tiga sama + pasangan",
      cards: ["8H", "8S", "8C", "5D", "5C"],
      note: "Pasangannya harus lebih rendah. Dikalahkan bentuk yang sama dengan tiga sama yang lebih tinggi.",
    },
    {
      show: rules.allow_runs,
      name: "Seri",
      cards: ["6C", "7D", "8H"],
      note: `Minimal ${rules.run_min} kartu berurutan, jenisnya bebas. Kartu 2 ${rules.run_with_two ? "boleh" : "tidak"} ikut.`,
    },
  ].filter((c) => c.show);

  const four = {
    declare: "Empat kartu bernilai sama adalah KARTU JENDRAL. Keluarkan saat giliranmu: permainan selesai, kamu menang, dan semua yang lain kalah.",
    instant: "Empat kartu bernilai sama adalah KARTU JENDRAL. Siapa yang mendapatkannya langsung menang begitu kartu selesai dibagikan, dan semua yang lain kalah.",
    bomb: "Empat kartu bernilai sama mengalahkan apa pun di meja, termasuk Joker.",
    off: "Empat kartu bernilai sama tidak punya arti khusus.",
  }[rules.four_kind];
  const when = {
    anytime: "",
    lead: " Hanya boleh saat kamu membuka putaran.",
    vs_single: " Hanya boleh saat melawan kartu satuan.",
  }[rules.four_when];

  return (
    <Dialog title="Cara main" onClose={onClose}>
      <div className="howto">
        <p>Habiskan kartumu lebih dulu dari yang lain.</p>

        <h3>Urutan kartu</h3>
        <div className="ladder" aria-label="Dari terendah: 3 sampai 10, J, Q, K, A, 2, lalu Joker">
          {["3C", "TD", "JS", "KH", "AS", "2D", ...(rules.jokers > 1 ? ["JB"] : []), ...(rules.jokers > 0 ? ["JR"] : [])].map((c) => (
            <Card key={c} code={c} className="small" />
          ))}
        </div>
        <p>
          Dari kiri paling rendah. Angka 2 di atas A
          {rules.jokers > 0 && ", dan Joker di atas 2"}
          {rules.jokers > 1 && rules.joker_order === "red_high" && ". Joker merah mengalahkan Joker hitam"}.{" "}
          {rules.suits_matter
            ? `Kalau nilainya sama, jenis yang menentukan: ${[...rules.suit_order].map((s) => suitNames[s]).join(", ")}, dari yang terendah.`
            : "Jenis kartu tidak menentukan, jadi nilai yang sama tidak bisa saling mengalahkan."}
        </p>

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
            Pemegang 3 keriting mulai{rules.opening_must_play && ", dan kartu itu harus ikut di langkah pertama"}. Kalau 3
            keriting tidak terbagi, pemegang kartu terendah yang mulai.
          </li>
          <li>
            Lawan kartu di meja dengan bentuk yang sama
            {rules.allow_runs && !rules.run_longer_beats && " dan jumlah yang sama"}, tapi lebih tinggi.
            {rules.jokers > 0 &&
              (rules.joker_beats === "any" ? " Satu Joker boleh melawan bentuk apa pun." : " Joker hanya melawan kartu satuan.")}
          </li>
          <li>
            {rules.pass_rule === "free" ? "Boleh pass kapan saja" : "Pass hanya boleh kalau tidak punya kartu yang bisa melawan"},
            kecuali saat membuka putaran.
            {rules.pass_locks ? " Yang pass menunggu sampai putaran berikutnya." : " Yang pass boleh ikut lagi saat gilirannya datang."}
          </li>
          <li>Kalau semua lawan pass, meja dibersihkan dan pemain terakhir membuka putaran baru.</li>
        </ul>

        <h3>Kartu Jendral</h3>
        <p>
          {four}
          {rules.four_kind === "declare" && when}
        </p>

        <h3>Akhir permainan</h3>
        <p>
          {rules.end_mode === "first_out"
            ? "Begitu ada yang kartunya habis, permainan selesai. Yang lain diurutkan dari sisa kartu paling sedikit."
            : "Permainan lanjut sampai semua pemain mendapat peringkat."}
        </p>
      </div>
    </Dialog>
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

const groups: { title: string; fields: Field[] }[] = [
  {
    title: "Meja",
    fields: [
      { key: "max_players", label: "Pemain paling banyak", options: [2, 3, 4, 5, 6].map((n) => ({ value: n, text: `${n}` })) },
      {
        key: "max_hand",
        label: "Kartu per pemain",
        options: [
          { value: 0, text: "Dibagi habis" },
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
    ],
  },
  {
    title: "Kekuatan kartu",
    fields: [
      { key: "jokers", label: "Jumlah Joker", options: [0, 1, 2].map((n) => ({ value: n, text: `${n}` })) },
      {
        key: "joker_order",
        label: "Joker merah dan hitam",
        show: (r) => r.jokers === 2,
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
      { key: "suits_matter", label: "Kalau nilainya sama", options: yesNo("Jenis menentukan", "Tidak bisa melawan") },
    ],
  },
  {
    title: "Yang boleh dikeluarkan",
    fields: [
      { key: "allow_pairs", label: "Pasangan saja", options: yesNo("Boleh", "Tidak") },
      { key: "allow_triples", label: "Tiga sama", options: yesNo("Boleh", "Tidak") },
      { key: "allow_full", label: "Tiga sama + pasangan lebih rendah", options: yesNo("Boleh", "Tidak") },
      { key: "allow_runs", label: "Seri", options: yesNo("Boleh", "Tidak") },
      {
        key: "run_min",
        label: "Panjang seri minimal",
        show: (r) => r.allow_runs,
        options: [3, 4, 5].map((n) => ({ value: n, text: `${n} kartu` })),
      },
      { key: "run_with_two", label: "Kartu 2 ikut seri", show: (r) => r.allow_runs, options: yesNo("Boleh", "Tidak") },
      { key: "run_longer_beats", label: "Seri lebih panjang", show: (r) => r.allow_runs, options: yesNo("Mengalahkan yang pendek", "Harus sama panjang") },
      { key: "flush_run_higher", label: "Seri satu jenis", show: (r) => r.allow_runs, options: yesNo("Di atas seri biasa", "Sama saja") },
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
          { value: "anytime", text: "Setiap giliran sendiri" },
          { value: "lead", text: "Saat membuka putaran" },
          { value: "vs_single", text: "Saat melawan satuan" },
        ],
      },
      {
        key: "end_mode",
        label: "Permainan selesai",
        options: [
          { value: "first_out", text: "Saat ada pemenang" },
          { value: "rank_all", text: "Saat semua dapat peringkat" },
        ],
      },
      {
        key: "next_starter",
        label: "Main lagi dimulai oleh",
        options: [
          { value: "opening_card", text: "Pemegang 3 keriting" },
          { value: "winner", text: "Pemenang" },
          { value: "loser", text: "Yang kalah" },
        ],
      },
    ],
  },
];

export function RulesForm({ value, onChange }: { value: RulesConfig; onChange: (r: RulesConfig) => void }) {
  return (
    <div className="rules-form">
      {groups.map((g) => (
        <fieldset key={g.title}>
          <legend>{g.title}</legend>
          {g.fields
            .filter((f) => !f.show || f.show(value))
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
