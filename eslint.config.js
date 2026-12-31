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
  {
    files: ["web/client/features/telemetry/*.ts"],
    ignores: ["web/client/features/telemetry/*.test.ts"],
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
        {
          name: "fetch",
          message: "Telemetry beacons must not retry or poll; a failed beacon is not repeated.",
        },
        {
          name: "setInterval",
          message: "Telemetry timers must run only while active; use setTimeout.",
        },
      ],
      "no-restricted-syntax": [
        "error",
        {
          selector: "CallExpression[callee.name='fetch']",
          message: "Telemetry beacons must not retry or poll; a failed beacon is not repeated.",
        },
        {
          selector: "CallExpression[callee.property.name='fetch']",
          message: "Telemetry beacons must not retry or poll; a failed beacon is not repeated.",
        },
        {
          selector: "CallExpression[callee.name='setInterval']",
          message: "Telemetry timers must run only while active; use setTimeout.",
        },
        {
          selector: "CallExpression[callee.property.name='setInterval']",
          message: "Telemetry timers must run only while active; use setTimeout.",
        },
        {
          selector: "MemberExpression[property.name='userAgent']",
          message: "Telemetry must not read user agent data.",
        },
        {
          selector: "MemberExpression[property.name='cookie']",
          message: "Telemetry must not read cookie data.",
        },
        {
          selector: "Identifier[name='localStorage']",
          message: "Telemetry must not read localStorage.",
        },
        {
          selector: "MemberExpression[property.name='search']",
          message: "Telemetry must not read URL query strings.",
        },
        {
          selector: "MemberExpression[property.name='textContent']",
          message: "Telemetry must not read page text.",
        },
        {
          selector: "Literal[value=/email|player_name|user_id/]",
          message: "Telemetry payloads must not carry user identifiers.",
        },
      ],
    },
  },
);
