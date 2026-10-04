import type { NextConfig } from "next";
import path from "node:path";
import { gatewayOrigin } from "./src/share/lib/gatewayOrigin";

const nextConfig: NextConfig = {
  output: "standalone",

  async rewrites() {
    const origin = gatewayOrigin();

    return [
      {
        source: "/api/:path*",
        destination: `${origin}/:path*`,
      },
    ];
  },
  turbopack: {
    root: path.resolve(__dirname),
  },
  experimental: {
    preloadEntriesOnStart: false,
  },
  allowedDevOrigins: [
    "192.168.1.*",
    "192.168.0.*",
    "10.*",
    "172.16.*",
    "localhost",
    "*.trycloudflare.com",
  ],
};

export default nextConfig;
