import type { Metadata, Viewport } from "next";
import { Newsreader, Hanken_Grotesk } from "next/font/google";
import Link from "next/link";
import "./globals.css";

const serif = Newsreader({
  subsets: ["latin"],
  style: ["normal", "italic"],
  axes: ["opsz"],
  variable: "--font-serif",
  display: "swap",
});
const sans = Hanken_Grotesk({
  subsets: ["latin"],
  variable: "--font-sans",
  display: "swap",
});

const siteUrl =
  process.env.NEXT_PUBLIC_SITE_URL ??
  (process.env.VERCEL_PROJECT_PRODUCTION_URL ? `https://${process.env.VERCEL_PROJECT_PRODUCTION_URL}` : "http://localhost:3000");

const description =
  "A self-evolving swarm of DeFi trading agents. Each agent pays for its own Claude calls, losers die, winners reproduce through gated mutation and crossover, and the survivors face a sealed held-out market.";

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: { default: "Cambrian: evolve the harness, not the model", template: "%s | Cambrian" },
  description,
  openGraph: {
    type: "website",
    siteName: "Cambrian",
    title: "Cambrian: evolve the harness, not the model",
    description,
    images: [{ url: "/og.png", width: 1200, height: 630, alt: "Family tree of evolving trading agents" }],
  },
  twitter: { card: "summary_large_image", title: "Cambrian: evolve the harness, not the model", description, images: ["/og.png"] },
};

export const viewport: Viewport = {
  themeColor: "#152029",
  colorScheme: "dark",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${serif.variable} ${sans.variable}`}>
      <body>
        <a className="skip" href="#main">
          Skip to content
        </a>
        <header className="site-header">
          <div className="wrap site-header-inner">
            <Link href="/" className="wordmark">
              <svg width="22" height="22" viewBox="0 0 32 32" aria-hidden="true">
                <path d="M4 16 H12 M12 16 C14 16 14 8 18 8 H28 M12 16 H22 M12 16 C14 16 14 24 18 24 H24" fill="none" stroke="currentColor" strokeWidth="2.5" strokeLinecap="round" />
                <text x="25" y="28" fontSize="10" fill="currentColor">†</text>
              </svg>
              Cambrian
            </Link>
            <nav aria-label="Site">
              {process.env.NEXT_PUBLIC_LIVE_FEED_URL && <Link href="/live/">Live</Link>}
              <Link href="/runs/">Runs</Link>
              <a href="https://github.com/veermshah/Cambrian">Source on GitHub</a>
            </nav>
          </div>
        </header>
        {/* Without JavaScript the hero replay never starts, so show the finished tree. */}
        <noscript dangerouslySetInnerHTML={{ __html: "<style>.phylo-canvas.is-pending .life,.phylo-canvas.is-pending .link,.phylo-canvas.is-pending .link-cross{visibility:visible!important}</style>" }} />
        <main id="main">{children}</main>
        <footer className="site-footer">
          <div className="wrap footer-inner">
            <p>
              Cambrian is open source. Read the code, the simulator and the bundle format on{" "}
              <a href="https://github.com/veermshah/Cambrian">GitHub</a>.
            </p>
            <p>
              Built by <a href="https://github.com/veermshah">Veer Shah</a>.
            </p>
          </div>
        </footer>
      </body>
    </html>
  );
}
