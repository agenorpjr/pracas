import type { NextConfig } from "next";

const nextConfig: NextConfig = {
  /* config options here */
  // O badge de dev do Next ficava sobre o rodapé do sidebar (botão "Sair").
  devIndicators: { position: "bottom-right" },
  cacheComponents: false,
  partialPrefetching: false,
  output: "standalone",
  turbopack: {
    rules: {
      "*.module.css": {
        loaders: [],
        as: "*.css",
      },
      "*.css": {
        loaders: ["@tailwindcss/turbopack"],
        as: "*.css",
      },
    },
  },
};

export default nextConfig;
