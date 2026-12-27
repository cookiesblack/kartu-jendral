import { useState } from "react";
import { logout, notify, rememberPlace, useNet } from "./net";

// Aturan merek Google mewajibkan logo G resmi di tombol ini. Berkasnya ditaruh
// di folder google; selama belum ada, tombolnya tampil tanpa logo.
const logo = Object.values(import.meta.glob<string>("./google/*.svg", { eager: true, query: "?url", import: "default" }))[0];

/** Tombol masuk, atau alasan kenapa tidak bisa dari alamat ini. */
export function GoogleButton() {
  const { googleURL } = useNet();
  if (!googleURL) return null;
  // Google hanya mengembalikan pemain ke satu alamat, dan data tamu di browser
  // tersimpan per alamat.
  if (location.origin !== googleURL)
    return (
      <p className="quiet left">
        Login Google hanya bisa dari <a href={googleURL}>{googleURL}</a>. Di alamat ini kamu tetap bisa main sebagai tamu.
      </p>
    );
  return (
    <a className="google" href="/api/google/start" onClick={rememberPlace}>
      {logo && <img src={logo} alt="" />}
      Masuk dengan Google
    </a>
  );
}

/** Ajakan masuk di tempat yang hanya bisa dipakai setelah login. */
export function LoginPrompt({ text }: { text: string }) {
  return (
    <div className="login">
      <p>{text}</p>
      <GoogleButton />
    </div>
  );
}

/** Bagian akun di lembar profil. */
export function Account({ onDone }: { onDone: () => void }) {
  const { googleURL, account, people } = useNet();
  const [busy, setBusy] = useState(false);
  if (!googleURL || !people) return null;
  if (!people.member)
    return <LoginPrompt text="Kamu main sebagai tamu. Masuk supaya kemenangan dan temanmu tetap ada saat ganti HP." />;
  return (
    <div className="login">
      <p>
        Masuk dengan Google{account && " sebagai "}
        <b>{account}</b>
      </p>
      <button
        disabled={busy}
        onClick={() => {
          setBusy(true);
          logout().then(onDone, (e) => {
            notify(e.message);
            setBusy(false);
          });
        }}
      >
        Keluar dari akun
      </button>
    </div>
  );
}
