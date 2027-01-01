import { useSyncExternalStore } from "react";

// Dua tema. Kain Merah memakai susunan lama (Classic.tsx), Teras Pantai memakai
// menu utama di Nav.tsx. Warnanya di styles.css, lewat data-theme di <html>.
// Berkas ini diimpor paling awal di main.tsx.

export type Theme = "teras" | "merah";
const NAMES: Record<Theme, string> = { teras: "Teras Pantai", merah: "Kain Merah" };
const BAR: Record<Theme, string> = { teras: "#f1e1cb", merah: "#2b0e14" }; // bilah browser di HP
const KEY = "jendral.tema";

const viewport = document.querySelector('meta[name="viewport"]');
const plain = viewport?.getAttribute("content") ?? "";
const phone = Math.min(screen.width, screen.height) < 600;

const saved = (): Theme => (localStorage.getItem(KEY) === "merah" ? "merah" : "teras");
let theme = saved();
const listeners = new Set<() => void>();

function apply(next: Theme) {
  theme = next;
  document.documentElement.dataset.theme = next;
  document.querySelector('meta[name="theme-color"]')?.setAttribute("content", BAR[next]);
  // Di Kain Merah, lembar dan tombolnya naik di atas keyboard HP.
  if (phone) viewport?.setAttribute("content", next === "merah" ? `${plain}, interactive-widget=resizes-content` : plain);
  listeners.forEach((f) => f());
}
apply(theme);
window.addEventListener("storage", (e) => e.key === KEY && apply(saved()));

export const useTheme = () =>
  useSyncExternalStore(
    (f) => {
      listeners.add(f);
      return () => listeners.delete(f);
    },
    () => theme,
  );

/** Pilihan tema, tersimpan di perangkat ini. */
export function ThemePicker() {
  const now = useTheme();
  return (
    <div className="themes" role="radiogroup" aria-label="Tema tampilan">
      {(Object.keys(NAMES) as Theme[]).map((t) => (
        <button
          type="button"
          key={t}
          role="radio"
          aria-checked={t === now}
          onClick={() => {
            localStorage.setItem(KEY, t);
            apply(t);
          }}
        >
          <i className={t} aria-hidden="true" />
          {NAMES[t]}
        </button>
      ))}
    </div>
  );
}
