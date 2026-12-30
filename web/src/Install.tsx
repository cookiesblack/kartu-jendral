import { useSyncExternalStore } from "react";
import { notify } from "./net";
import logo from "./tarsius.svg";

// Pemasangan ke layar utama Android. Chrome memberi tahu lewat
// beforeinstallprompt kalau game bisa dipasang, biasanya setelah pemain
// membukanya sekitar 30 detik, dan tidak pernah kalau sudah terpasang.

interface InstallEvent extends Event {
  prompt(): Promise<unknown>;
  userChoice: Promise<{ outcome: "accepted" | "dismissed" }>;
}

const CLOSED = "jendral.pasang"; // kapan pemberitahuan terakhir ditutup
const QUIET = 30 * 24 * 60 * 60 * 1000;

let offer: InstallEvent | null = null;
const listeners = new Set<() => void>();
function set(e: InstallEvent | null) {
  offer = e;
  listeners.forEach((f) => f());
}

function close() {
  localStorage.setItem(CLOSED, String(Date.now()));
  set(null);
}

if (/Android/i.test(navigator.userAgent)) {
  addEventListener("beforeinstallprompt", (e) => {
    e.preventDefault(); // tawaran bawaan Chrome diganti pemberitahuan ini
    const quiet = Date.now() - Number(localStorage.getItem(CLOSED) ?? 0) < QUIET;
    if (!quiet && !matchMedia("(display-mode: standalone)").matches) set(e as InstallEvent);
  });
  addEventListener("appinstalled", () => {
    set(null);
    notify("Jendral sudah ada di layar utama.");
  });
  // Chrome bisa meminta service worker sebelum menawarkan pemasangan.
  if ("serviceWorker" in navigator) addEventListener("load", () => navigator.serviceWorker.register("/sw.js").catch(() => {}));
}

/** Tampil di beranda saja, jadi tidak pernah menutupi kartu atau ketentuan. */
export function InstallNotice() {
  const e = useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => offer,
  );
  if (!e) return null;

  async function install() {
    set(null); // satu tawaran hanya bisa dipakai sekali
    try {
      await e!.prompt();
      if ((await e!.userChoice).outcome === "dismissed") close();
    } catch {
      notify("Belum bisa dipasang. Coba lewat menu Chrome, lalu Tambahkan ke layar utama.");
    }
  }

  return (
    <section className="install" aria-label="Pasang Jendral">
      <img src={logo} alt="" />
      <p role="status">Pasang Jendral di layar utama</p>
      <button className="primary" onClick={install}>
        Pasang
      </button>
      <button className="icon" onClick={close} aria-label="Tutup">
        <svg viewBox="0 0 24 24" aria-hidden="true">
          <path d="M5 5l14 14M19 5L5 19" />
        </svg>
      </button>
    </section>
  );
}
