import { useState } from "react";
import { Wordmark } from "./App";
import { Avatar } from "./Avatar";
import { PublicRooms, RoomDoor, Solo } from "./Home";
import { InstallNotice } from "./Install";
import { notify, useNet } from "./net";
import { ProfileSheet, type PageName } from "./Nav";
import { ActivePlayers, PeopleButtons } from "./People";
import { HowToPlay } from "./Rules";
import { TermsText } from "./Terms";
import { useRules } from "./Tutorial";
import { Dialog, HelpButton, SoundToggle } from "./ui";

/**
 * Beranda Kain Merah, dengan susunan lama tanpa menu utama. Halaman yang di
 * Teras Pantai punya alamat sendiri terbuka di sini sebagai lembar (at).
 */
export function ClassicHome({ at, go }: { at?: PageName; go: (to?: PageName) => void }) {
  const { profile, people, googleURL } = useNet();
  const rules = useRules((e) => notify(e.message));
  const [open, setOpen] = useState<"" | "profile" | "help" | "terms">(at === "guide" ? "help" : "");
  const close = () => {
    setOpen("");
    if (at) go();
  };
  return (
    <main className="home">
      <nav>
        <button className="me" onClick={() => setOpen("profile")} aria-label="Ganti nama, avatar, atau tampilan">
          <Avatar id={profile!.avatar} />
          <span>{profile!.name}</span>
        </button>
        <span className="spacer" />
        {googleURL && people && !people.member && (
          <button className="link" onClick={() => setOpen("profile")}>
            Login
          </button>
        )}
        <SoundToggle />
        <HelpButton onClick={() => setOpen("help")} />
      </nav>
      <Wordmark />
      <Solo />

      <RoomDoor title="Main bersama teman" />

      <PublicRooms onAll={() => go("rooms")} />

      <ActivePlayers onAll={() => go("players")} />

      <PeopleButtons start={at === "top" || at === "friends" ? at : ""} onClose={() => at && go()} />

      <button className="link" onClick={() => setOpen("terms")}>
        Ketentuan penggunaan
      </button>
      <button className="link" onClick={() => setOpen("profile")}>
        Ganti tampilan
      </button>
      <InstallNotice />

      {open === "terms" && (
        <Dialog title="Ketentuan" onClose={close}>
          <TermsText />
        </Dialog>
      )}
      {open === "profile" && <ProfileSheet onClose={close} />}
      {open === "help" && rules && <HowToPlay rules={rules} onClose={close} />}
    </main>
  );
}
