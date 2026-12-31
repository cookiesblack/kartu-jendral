import { useEffect, type ReactNode } from "react";
import { Page } from "./Nav";
import { useTheme } from "./theme";
import type { Reply } from "./types";

/** Yang diterima setiap halaman daftar dari App. */
export interface PageProps {
  page: number;
  onPage: (page: number) => void;
  onBack: () => void;
}

/** Judul panel di beranda dengan tautan ke halaman lengkapnya. */
export function PanelHead({ title, onAll }: { title: string; onAll: () => void }) {
  return (
    <div className="panel-head">
      <h2>{title}</h2>
      <button className="link" onClick={onAll} aria-label={`Lihat semua ${title}`}>
        Lihat semua
      </button>
    </div>
  );
}

/** Kerangka halaman daftar. Reply adalah jawaban server untuk halaman yang diminta. menu dan head hanya tampil di Teras Pantai. */
export function ListPage({ title, page, reply, onPage, onBack, menu, head, children }: PageProps & { title: string; reply: Reply | null; menu: string; head: ReactNode; children: ReactNode }) {
  const theme = useTheme();
  // Daftarnya bisa memendek, lalu server mengirim halaman terakhir yang masih ada.
  const last = reply?.pages ?? page;
  useEffect(() => {
    if (page > last) onPage(last);
  }, [page, last]);
  const pager = last > 1 && (
    <Pager
      page={Math.min(page, last)}
      pages={last}
      onPage={(n) => {
        onPage(n);
        scrollTo(0, 0);
      }}
    />
  );
  if (theme === "teras")
    return (
      <Page title={menu} className="all">
        {head}
        <section className="panel">
          {menu !== title && <h2>{title}</h2>}
          {children}
        </section>
        {pager}
      </Page>
    );
  return (
    <main className="home list-page">
      <nav>
        <button className="icon" onClick={onBack} aria-label="Kembali ke beranda">
          <svg viewBox="0 0 24 24" aria-hidden="true">
            <path d="M15 5l-7 7 7 7" />
          </svg>
        </button>
        <h1>{title}</h1>
      </nav>
      <section className="panel">{children}</section>
      {pager}
    </main>
  );
}

/** Nomor halaman: yang pertama, yang terakhir, dan yang di sekitar halaman ini. */
function Pager({ page, pages, onPage }: { page: number; pages: number; onPage: (page: number) => void }) {
  const shown = [...new Set([1, page - 1, page, page + 1, pages])].filter((n) => n >= 1 && n <= pages);
  return (
    <div className="pager" role="navigation" aria-label="Halaman">
      {shown.flatMap((n, i) => [
        i > 0 && n - shown[i - 1] > 1 && (
          <span key={`…${n}`} aria-hidden="true">
            …
          </span>
        ),
        <button key={n} aria-label={`Halaman ${n}`} aria-current={n === page ? "page" : undefined} onClick={() => onPage(n)}>
          {n}
        </button>,
      ])}
    </div>
  );
}
