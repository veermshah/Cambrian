import type { NextConfig } from "next";

// Every page is prerendered from the run bundles in public/runs. The two
// route handlers under app/api are the only code that runs on a server: one
// keeps the last live snapshot, the other keeps the free host awake.
const nextConfig: NextConfig = {
  trailingSlash: true,
  images: { unoptimized: true },
  reactStrictMode: true,
  poweredByHeader: false,
};

export default nextConfig;
