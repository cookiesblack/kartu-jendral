import { useState, type ReactNode } from "react";
import { acceptTerms, loadTerms, useNet } from "./net";
import { Wordmark } from "./App";

/** Tebal dan miring di dalam satu baris ketentuan. */
function inline(line: string): ReactNode[] {
  return line.split(/(\*\*[^*]+\*\*|\*[^*]+\*)/).map((part, i) =>
    part.startsWith("**") ? <b key={i}>{part.slice(2, -2)}</b> : part.startsWith("*") ? <i key={i}>{part.slice(1, -1)}</i> : part,
  );
}

/** Menampilkan teks ketentuan dari server persis seperti ditulis. */
export function TermsText() {
  const { terms } = useNet();
  if (!terms) return <LoadTerms />;
  const out: ReactNode[] = [];
  let items: ReactNode[] = [];
  const flush = () => {
    if (items.length) out.push(<ul key={out.length}>{items}</ul>);
    items = [];
  };
  terms.text.split("\n").forEach((line, i) => {
    if (line.startsWith("- ")) {
      items.push(<li key={i}>{inline(line.slice(2))}</li>);
      return;
    }
    flush();
    if (line.startsWith("### ")) out.push(<h3 key={i}>{inline(line.slice(4))}</h3>);
    else if (line.startsWith("# ")) out.push(<h2 key={i}>{inline(line.slice(2))}</h2>);
    else if (line.trim()) out.push(<p key={i}>{inline(line)}</p>);
  });
  flush();
  return <article className="terms">{out}</article>;
}

function LoadTerms() {
  const [state, setState] = useState<"" | "busy" | "failed">("");
  return (
    <div className="load-terms">
      <p className="quiet">{state === "failed" ? "Ketentuan belum bisa dimuat. Periksa internetmu." : "Memuat ketentuan…"}</p>
      <button
        disabled={state === "busy"}
        onClick={() => {
          setState("busy");
          loadTerms().catch(() => setState("failed"));
        }}
      >
        Coba lagi
      </button>
    </div>
  );
}

/** Layar pertama sebelum game bisa dipakai. */
export function TermsGate() {
  const { terms } = useNet();
  const [declined, setDeclined] = useState(false);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  if (declined) {
    return (
      <main className="home">
        <Wordmark />
        <section className="panel">
          <h2>Kamu belum menyetujui ketentuan</h2>
          <p>Jendral hanya bisa dimainkan setelah ketentuan penggunaannya disetujui. Kalau tidak setuju, silakan tutup halaman ini.</p>
          <button onClick={() => setDeclined(false)}>Baca lagi ketentuannya</button>
        </section>
      </main>
    );
  }
  return (
    <main className="gate">
      <div className="scroll" tabIndex={0}>
        <TermsText />
      </div>
      <footer>
        {error && (
          <p className="error" role="alert">
            {error}
          </p>
        )}
        <button onClick={() => setDeclined(true)}>Tidak setuju</button>
        <button
          className="primary"
          disabled={!terms || busy}
          onClick={() => {
            setBusy(true);
            acceptTerms().catch((e) => {
              setError(e.message);
              setBusy(false);
            });
          }}
        >
          Lanjutkan
        </button>
      </footer>
    </main>
  );
}
