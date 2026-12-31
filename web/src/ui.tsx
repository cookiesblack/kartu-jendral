import { useEffect, useRef, useState, type ReactNode } from "react";
import { notify } from "./net";
import { setSound, soundOn, sounds } from "./sound";
import { leads, type Seat } from "./types";

export function Dialog({
  title,
  onClose,
  children,
  footer,
}: {
  title: string;
  onClose?: () => void;
  children: ReactNode;
  footer?: ReactNode;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    ref.current?.showModal();
    ref.current?.querySelector<HTMLElement>("[data-focus]")?.focus(); // showModal memilih tombol tutup
  }, []);
  return (
    <dialog
      ref={ref}
      onCancel={(e) => {
        e.preventDefault();
        onClose?.();
      }}
      onClick={(e) => e.target === ref.current && onClose?.()}
    >
      <div className="sheet">
        <header>
          <h2>{title}</h2>
          {onClose && (
            <button className="icon" onClick={onClose} aria-label="Tutup">
              <svg viewBox="0 0 24 24" aria-hidden="true">
                <path d="M5 5l14 14M19 5L5 19" />
              </svg>
            </button>
          )}
        </header>
        <div className="body">{children}</div>
        {footer && <footer>{footer}</footer>}
      </div>
    </dialog>
  );
}

/** Skor pemain di room ini. Yang tertinggi diberi warna. */
export function Score({ seats, seat }: { seats: Seat[]; seat: Seat }) {
  if (seat.score === undefined) return null;
  const top = leads(seats, seat);
  return (
    <span className={`score ${top ? "top" : ""}`} role="img" aria-label={`Skor ${seat.score}${top ? ", tertinggi" : ""}`}>
      ★{seat.score}
    </span>
  );
}

/** label menuliskan nama tombol di bawah ikonnya. */
export function SoundToggle({ label }: { label?: boolean }) {
  const [on, set] = useState(soundOn());
  return (
    <button
      className={label ? "tool" : "icon"}
      aria-pressed={on}
      aria-label={on ? "Matikan suara" : "Nyalakan suara"}
      onClick={() => {
        setSound(!on);
        set(!on);
        if (!on) sounds.turn();
      }}
    >
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M4 9.5v5h3.5L12 18.5v-13L7.5 9.5z" />
        {on ? <path d="M15.5 9a4.2 4.2 0 0 1 0 6M18 6.5a7.8 7.8 0 0 1 0 11" /> : <path d="M16 9.5l5 5M21 9.5l-5 5" />}
      </svg>
      {label && <span>Suara</span>}
    </button>
  );
}

export function HelpButton({ onClick, label }: { onClick: () => void; label?: boolean }) {
  return (
    <button className={label ? "tool" : "icon"} onClick={onClick} aria-label="Cara main">
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M8.5 9a3.5 3.5 0 1 1 5 3.2c-1 .5-1.5 1.1-1.5 2.3M12 18v.2" />
      </svg>
      {label && <span>Cara main</span>}
    </button>
  );
}

export const NAME_MAX = 30; // nama room, sama dengan batas server
export const PIN_MIN = 3;
const PIN_MAX = 10;

/** Kolom PIN room: hanya angka, dan nol di depan tetap dihitung. */
export function PinInput({ value, onChange, autoFocus, placeholder }: { value: string; onChange: (pin: string) => void; autoFocus?: boolean; placeholder?: string }) {
  return (
    <input
      className="pin"
      value={value}
      onChange={(e) => onChange(e.target.value.replace(/[^0-9]/g, "").slice(0, PIN_MAX))}
      placeholder={placeholder ?? `${PIN_MIN} sampai ${PIN_MAX} angka`}
      aria-label="PIN room"
      inputMode="numeric"
      autoComplete="off"
      autoFocus={autoFocus}
      data-focus={autoFocus || undefined}
    />
  );
}

export function LockIcon() {
  return (
    <svg className="lock" viewBox="0 0 24 24" role="img" aria-label="Memakai PIN">
      <path d="M7 11V8a5 5 0 0 1 10 0v3" />
      <rect x="5" y="11" width="14" height="10" rx="2" />
    </svg>
  );
}

export function RobotIcon() {
  return (
    <svg className="robot" viewBox="0 0 24 24" aria-hidden="true">
      <path d="M12 7V3.5M2.5 13v3M21.5 13v3M9 16.5h6" />
      <rect x="5" y="7" width="14" height="13" rx="3.5" />
      <path d="M9 12v.5M15 12v.5" />
    </svg>
  );
}

/**
 * Penanda room yang computers-nya menyala. Botnya sendiri tidak ditandai, jadi
 * ikon ini wajib ada di sebelah nama room, sebelum masuk dan di dalamnya.
 */
export function BotMark() {
  return (
    <button type="button" className="bot-mark" title="Ada bot" aria-label="Ada bot di room ini" onClick={() => notify("Ada bot di room ini.")}>
      <RobotIcon />
    </button>
  );
}
