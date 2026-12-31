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
  {
    files: ["web/client/**/*.ts"],
    ignores: ["web/client/**/*.test.ts"],
    rules: {
      "no-restricted-globals": [
        "error",
        {
          name: "process",
          message: "Browser client code cannot use Node globals; keep it out of the bundle.",
        },
        {
          name: "Buffer",
          message: "Browser client code cannot use Node globals; keep it out of the bundle.",
        },
        {
          name: "require",
          message: "Browser client code cannot use Node globals; keep it out of the bundle.",
        },
      ],
      "no-restricted-imports": [
        "error",
        {
          patterns: [
            {
              group: ["node:*"],
              message: "Browser client code cannot import Node built-in modules.",
            },
          ],
        },
      ],
    },
  },
);
