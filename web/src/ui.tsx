import { useEffect, useRef, useState, type ReactNode } from "react";
import { setSound, soundOn, sounds } from "./sound";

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

export function SoundToggle() {
  const [on, set] = useState(soundOn());
  return (
    <button
      className="icon"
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
    </button>
  );
}

export function HelpButton({ onClick }: { onClick: () => void }) {
  return (
    <button className="icon" onClick={onClick} aria-label="Cara main">
      <svg viewBox="0 0 24 24" aria-hidden="true">
        <path d="M8.5 9a3.5 3.5 0 1 1 5 3.2c-1 .5-1.5 1.1-1.5 2.3M12 18v.2" />
      </svg>
    </button>
  );
}
