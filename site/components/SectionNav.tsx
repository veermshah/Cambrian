"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";

const SECTIONS = [
  { href: "/", label: "Overview" },
  { href: "/tree/", label: "Family tree" },
  { href: "/leaderboard/", label: "Leaderboard" },
  { href: "/archive/", label: "Archive" },
  { href: "/timeline/", label: "Timeline" },
  { href: "/holdout/", label: "Held-out test" },
];

export default function SectionNav({ base }: { base: string }) {
  const pathname = usePathname() ?? "/";
  const norm = (p: string) => (p.endsWith("/") ? p : `${p}/`);
  const here = norm(pathname);
  return (
    <nav className="section-nav" aria-label="Run sections">
      <ul>
        {SECTIONS.map((s) => {
          const href = norm(`${base}${s.href}`);
          const active = s.href === "/" ? here === href : here.startsWith(href);
          return (
            <li key={s.href}>
              <Link href={href} aria-current={active ? "page" : undefined}>
                {s.label}
              </Link>
            </li>
          );
        })}
      </ul>
    </nav>
  );
}
