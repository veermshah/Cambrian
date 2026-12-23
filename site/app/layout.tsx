import type { Metadata, Viewport } from "next";
import { EB_Garamond, IM_Fell_English, IM_Fell_Great_Primer_SC } from "next/font/google";
import Link from "next/link";
import "./globals.css";

const fell = IM_Fell_English({ subsets: ["latin"], weight: "400", style: ["normal", "italic"], variable: "--font-fell", display: "swap" });
const caps = IM_Fell_Great_Primer_SC({ subsets: ["latin"], weight: "400", variable: "--font-caps", display: "swap" });
const garamond = EB_Garamond({ subsets: ["latin"], variable: "--font-garamond", display: "swap" });

const siteUrl =
  process.env.NEXT_PUBLIC_SITE_URL ??
  (process.env.VERCEL_PROJECT_PRODUCTION_URL ? `https://${process.env.VERCEL_PROJECT_PRODUCTION_URL}` : "http://localhost:3000");

const title = "Cambrian: trading agents that breed, mutate and die";
const description =
  "A swarm of small programs trades crypto with pretend money. The ones that keep losing die, and the ones that earn have children a little different from themselves. Watch it live, or grow your own in the browser.";

export const metadata: Metadata = {
  metadataBase: new URL(siteUrl),
  title: { default: title, template: "%s | Cambrian" },
  description,
  openGraph: {
    type: "website",
    siteName: "Cambrian",
    title,
    description,
    images: [{ url: "/og.png", width: 1200, height: 630, alt: "The word Cambrian, engraved, framed by animals from the Cambrian seas" }],
  },
  twitter: { card: "summary_large_image", title, description, images: ["/og.png"] },
};

export const viewport: Viewport = {
  themeColor: "#f4efe2",
  colorScheme: "light",
};

export default function RootLayout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="en" className={`${fell.variable} ${caps.variable} ${garamond.variable}`}>
      <body>
        <a className="skip" href="#main">
          Skip to content
        </a>
        <header className="site-header">
          <div className="wrap site-header-inner">
            <Link href="/" className="wordmark">
              Cambrian
            </Link>
            <nav aria-label="Site">
              {process.env.NEXT_PUBLIC_LIVE_FEED_URL && <Link href="/live/">Live swarm</Link>}
              <Link href="/grow/">Grow your own</Link>
              <Link href="/runs/">Recorded runs</Link>
              <a href="https://github.com/veermshah/Cambrian">GitHub</a>
            </nav>
          </div>
        </header>
        {/* Without JavaScript the hero replay never starts, so show the finished tree. */}
        <noscript dangerouslySetInnerHTML={{ __html: "<style>.phylo-canvas.is-pending .life,.phylo-canvas.is-pending .link,.phylo-canvas.is-pending .link-cross{visibility:visible!important}</style>" }} />
        <main id="main">{children}</main>
        <footer className="site-footer">
          <div className="wrap footer-inner">
            <p>
              An experiment in evolving software. No real money is traded here, and nothing on this site is financial
              advice. The code is on <a href="https://github.com/veermshah/Cambrian">GitHub</a>.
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
