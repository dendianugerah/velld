import { dirname } from "path";
import { fileURLToPath } from "url";
import { FlatCompat } from "@eslint/eslintrc";

const __filename = fileURLToPath(import.meta.url);
const __dirname = dirname(__filename);

const compat = new FlatCompat({
  baseDirectory: __dirname,
});

const eslintConfig = [
  { ignores: [".next/**", "out/**", "build/**", "next-env.d.ts"] },
  ...compat.extends("next/core-web-vitals", "next/typescript"),
  {
    files: [
      "app/**/*.{ts,tsx}",
      "components/views/**/*.{ts,tsx}",
      "components/layout/**/*.{ts,tsx}",
    ],
    rules: {
      "no-restricted-imports": [
        "error",
        {
          paths: [
            {
              name: "@cloudflare/kumo/components/button",
              message:
                "Use @/components/ui/button so button variants and interaction states stay consistent.",
            },
            {
              name: "@cloudflare/kumo/components/input",
              message:
                "Use @/components/ui/input or form-field for shared field styling.",
            },
            {
              name: "@cloudflare/kumo/components/select",
              message:
                "Use @/components/ui/select for shared control sizing and focus styling.",
            },
            {
              name: "@cloudflare/kumo/components/layer-card",
              message:
                "Use @/components/ui/surface for consistent borders and surfaces.",
            },
          ],
        },
      ],
    },
  },
];

export default eslintConfig;
