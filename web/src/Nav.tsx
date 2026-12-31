import { createContext, useContext, useState, type ReactNode } from "react";
import { Wordmark } from "./App";
import { Avatar } from "./Avatar";
import { Account } from "./Google";
import { ProfileForm } from "./Home";
import { useNet } from "./net";
import { ThemePicker } from "./theme";
import { Dialog, SoundToggle } from "./ui";

/** Halaman selain beranda. Masing-masing punya alamat sendiri, lihat App. */
export type PageName = "rooms" | "players" | "friends" | "top" | "guide";

/** Halaman yang sedang terbuka, dan cara pindah. Tanpa nama berarti beranda. */
export const Nav = createContext<{ at?: PageName; go: (to?: PageName) => void }>({ go: () => {} });

const TABS: { to?: PageName; also?: PageName; label: string; icon: string }[] = [
  { label: "Beranda", icon: "M3.5 11.5 12 4l8.5 7.5M6 10v9.5h12V10M10 19.5v-5h4v5" },
  { to: "rooms", label: "Room", icon: "M5.5 20.5v-16a1 1 0 0 1 1-1h11a1 1 0 0 1 1 1v16M3 20.5h18M14.8 12v.4" },
  {
    to: "players",
    also: "friends",
    label: "Pemain",
    icon: "M9 11.5a3.6 3.6 0 1 0 0-7.2 3.6 3.6 0 0 0 0 7.2ZM2.5 20c.5-3.8 3-5.6 6.5-5.6s6 1.8 6.5 5.6M16 4.7a3.5 3.5 0 0 1 0 6.6M18 14.8c2 .8 3.2 2.6 3.5 5.2",
  },
  { to: "top", label: "Juara", icon: "M7.5 4h9v6a4.5 4.5 0 0 1-9 0ZM7.5 5.5H4c0 3.5 1.2 5 3.8 5.3M16.5 5.5H20c0 3.5-1.2 5-3.8 5.3M12 14.5V18M8.5 20.5h7M9.5 20.5c0-1.7 1-2.5 2.5-2.5s2.5.8 2.5 2.5" },
  { to: "guide", label: "Cara main", icon: "M12 6.5C10 5 7 4.5 3.5 4.5V18c3.5 0 6.5.5 8.5 2 2-1.5 5-2 8.5-2V4.5C17 4.5 14 5 12 6.5ZM12 6.5V20" },
];

/** Menu utama: di bawah layar HP, di baris atas layar lebar. */
function Tabs() {
  const { at, go } = useContext(Nav);
  const waiting = useNet().people?.requests.length ?? 0;
  return (
    <nav className="tabs" aria-label="Menu utama">
      {TABS.map(({ to, also, label, icon }) => {
        const badge = to === "players" && waiting > 0;
        return (
          <button key={label} aria-current={at === to || (also && at === also) ? "page" : undefined} onClick={() => go(to)}>
            <span>
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d={icon} />
              </svg>
              {badge && (
                <i className="badge" role="img" aria-label={`${waiting} permintaan teman`}>
                  {waiting}
                </i>
              )}
            </span>
            {label}
          </button>
        );
      })}
    </nav>
  );
}

/** Kerangka beranda dan setiap halaman menu di Teras Pantai. */
export function Page({ title, className = "", children }: { title?: string; className?: string; children: ReactNode }) {
  const { profile, people, googleURL } = useNet();
  const [open, setOpen] = useState(false);
  const guest = googleURL && people && !people.member;
  return (
    <main className={`home tabbed ${title ? "titled" : ""} ${className}`}>
      <header className="masthead">
        <Wordmark small={!!title} />
        {title && <h1 className="title">{title}</h1>}
        <Tabs />
        <SoundToggle label />
        <button className="tool" onClick={() => setOpen(true)} aria-label={guest ? "Login, profil, dan tema" : "Profil dan tema"}>
          <Avatar id={profile!.avatar} />
          <span className={guest ? "" : "name"}>{guest ? "Login" : profile!.name}</span>
        </button>
      </header>
      {children}
      {open && <ProfileSheet onClose={() => setOpen(false)} />}
    </main>
  );
}

export function ProfileSheet({ onClose }: { onClose: () => void }) {
  return (
    <Dialog title="Profil" onClose={onClose}>
      <Account onDone={onClose} />
      <ProfileForm submit="Simpan" onDone={onClose} />
      <h3>Tampilan</h3>
      <ThemePicker />
    </Dialog>
  );
}

/** Dua halaman di dalam menu Pemain. */
export function PeopleTabs() {
  const { at, go } = useContext(Nav);
  const waiting = useNet().people?.requests.length ?? 0;
  return (
    <div className="segments">
      <button aria-current={at === "players" ? "page" : undefined} onClick={() => go("players")}>
        Pemain aktif
      </button>
      <button aria-current={at === "friends" ? "page" : undefined} onClick={() => go("friends")}>
        Teman{" "}
        {waiting > 0 && (
          <span className="badge" role="img" aria-label={`${waiting} permintaan`}>
            {waiting}
          </span>
        )}
      </button>
    </div>
  );
}
