import js from "@eslint/js";
import tseslint from "typescript-eslint";

export default tseslint.config(
  {
    ignores: [
      "node_modules/**",
      "tmp/**",
      "data/**",
      "changes/**",
      "web/static/**",
      "web/templates/**",
      "web/tailwind/**",
      "web/sw.js",
    ],
  },
  js.configs.recommended,
  ...tseslint.configs.recommendedTypeChecked,
  {
    files: ["scripts/**/*.ts"],
    languageOptions: {
      parserOptions: {
        project: ["./tsconfig.scripts.json"],
        tsconfigRootDir: import.meta.dirname,
      },
    },
  },
  {
    files: ["web/client/**/*.ts"],
    languageOptions: {
      parserOptions: {
        project: ["./tsconfig.client.json"],
        tsconfigRootDir: import.meta.dirname,
      },
    },
  },
);
