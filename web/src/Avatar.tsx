// Enam hewan Sulawesi, digambar sendiri dari bentuk sederhana.

const ART: Record<string, { name: string; bg: string; art: React.ReactNode }> = {
  tarsius: {
    name: "Tarsius",
    bg: "#d9a066",
    art: (
      <>
        <path d="M9 20c-3-7 1-11 6-8M39 20c3-7-1-11-6-8" fill="#8a5a3a" />
        <ellipse cx="24" cy="27" rx="15" ry="14" fill="#a8734b" />
        <circle cx="17" cy="25" r="6.6" fill="#fff3d6" />
        <circle cx="31" cy="25" r="6.6" fill="#fff3d6" />
        <circle cx="18" cy="25" r="3.4" fill="#2a1a16" />
        <circle cx="30" cy="25" r="3.4" fill="#2a1a16" />
        <path d="M22 32h4l-2 2.5z" fill="#2a1a16" />
      </>
    ),
  },
  yaki: {
    name: "Yaki",
    bg: "#7fa8a1",
    art: (
      <>
        <path d="M24 3c4 5 4 8 3 11h-6c-1-3-1-6 3-11z" fill="#1d1b20" />
        <circle cx="24" cy="26" r="16" fill="#1d1b20" />
        <path d="M24 16c7 0 10 5 9 11-1 7-5 12-9 12s-8-5-9-12c-1-6 2-11 9-11z" fill="#5b4a4d" />
        <circle cx="19" cy="24" r="2.4" fill="#f2a63b" />
        <circle cx="29" cy="24" r="2.4" fill="#f2a63b" />
        <path d="M21 32q3 2 6 0" stroke="#1d1b20" strokeWidth="1.8" fill="none" strokeLinecap="round" />
      </>
    ),
  },
  maleo: {
    name: "Maleo",
    bg: "#e8b8a2",
    art: (
      <>
        <path d="M12 48c0-10 4-15 12-15s12 5 12 15z" fill="#26252c" />
        <circle cx="23" cy="22" r="12" fill="#35333c" />
        <path d="M14 13c0-6 5-9 10-8 5 1 7 4 6 9-5-3-11-3-16-1z" fill="#1a191f" />
        <circle cx="25" cy="21" r="5" fill="#f1c65b" />
        <circle cx="26" cy="21" r="2.3" fill="#1a191f" />
        <path d="M33 21l12 4-11 4z" fill="#d8dde0" />
      </>
    ),
  },
  anoa: {
    name: "Anoa",
    bg: "#b9c48a",
    art: (
      <>
        <path d="M16 17L10 3l10 11zM32 17l6-14-10 11z" fill="#efe5cd" />
        <path d="M7 20l9-1-3 6zM41 20l-9-1 3 6z" fill="#4a3026" />
        <path d="M24 12c8 0 11 6 10 14-1 9-4 15-10 15s-9-6-10-15c-1-8 2-14 10-14z" fill="#5f3f31" />
        <ellipse cx="24" cy="36" rx="7" ry="5.5" fill="#3a251d" />
        <circle cx="19" cy="25" r="2.2" fill="#fff3d6" />
        <circle cx="29" cy="25" r="2.2" fill="#fff3d6" />
        <circle cx="21.5" cy="35.5" r="1.2" fill="#b98f77" />
        <circle cx="26.5" cy="35.5" r="1.2" fill="#b98f77" />
      </>
    ),
  },
  babirusa: {
    name: "Babirusa",
    bg: "#9bb7d4",
    art: (
      <>
        <path d="M11 17l3-9 6 6zM37 17l-3-9-6 6z" fill="#7b6660" />
        <ellipse cx="24" cy="26" rx="14" ry="15" fill="#98807a" />
        <ellipse cx="24" cy="33" rx="6.5" ry="5" fill="#6f5a55" />
        <path d="M16 31c-5-3-5-11 0-14M32 31c5-3 5-11 0-14" stroke="#fff6e2" strokeWidth="2.6" fill="none" strokeLinecap="round" />
        <circle cx="19" cy="23" r="2" fill="#1f1817" />
        <circle cx="29" cy="23" r="2" fill="#1f1817" />
        <circle cx="22" cy="33" r="1.2" fill="#1f1817" />
        <circle cx="26" cy="33" r="1.2" fill="#1f1817" />
      </>
    ),
  },
  penyu: {
    name: "Penyu",
    bg: "#f0cf7a",
    art: (
      <>
        <path d="M10 22C3 18 2 26 5 31l8-4zM38 22c7-4 8 4 5 9l-8-4z" fill="#4f8a6b" />
        <circle cx="24" cy="12" r="7.5" fill="#5f9d7b" />
        <ellipse cx="24" cy="30" rx="14.5" ry="14" fill="#2f5d4c" />
        <path d="M24 20l7 5v8l-7 5-7-5v-8z" fill="#6fae7f" />
        <circle cx="21" cy="11" r="1.6" fill="#14261f" />
        <circle cx="27" cy="11" r="1.6" fill="#14261f" />
      </>
    ),
  },
};

export const AVATARS = Object.keys(ART);
export const avatarName = (id: string) => ART[id]?.name ?? "Avatar";

export function Avatar({ id }: { id: string }) {
  const a = ART[id] ?? ART.yaki;
  return (
    <svg className="avatar" viewBox="0 0 48 48" aria-hidden="true">
      <rect width="48" height="48" fill={a.bg} />
      {a.art}
    </svg>
  );
}
