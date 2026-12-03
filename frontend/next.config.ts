import type { NextConfig } from "next";

// The browser only ever talks to this Next.js origin. /api/* is proxied to
// the Go API, so the httpOnly refresh cookie is first-party (no cross-site
// cookie issues on Vercel). Rewrites are resolved at build time: set API_URL
// in the environment that runs `next build` (e.g. Vercel project settings).
const apiUrl = process.env.API_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  // Tailwind CSS v4 runs as a Turbopack loader (no PostCSS config).
  turbopack: {
    rules: {
      "*.css": { loaders: ["@tailwindcss/turbopack"], as: "*.css" },
    },
  },
  async rewrites() {
    return [
      { source: "/api/:path*", destination: `${apiUrl}/api/:path*` },
      { source: "/swagger/:path*", destination: `${apiUrl}/swagger/:path*` },
    ];
  },
};

export default nextConfig;
