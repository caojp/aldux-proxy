/** @type {import('tailwindcss').Config} */

export default {
  darkMode: "class",
  content: ["./index.html", "./src/**/*.{js,ts,jsx,tsx}"],
  theme: {
    container: {
      center: true,
    },
    extend: {
      colors: {
        primary: {
          50: "#ecfeff",
          100: "#cffafe",
          200: "#a5f3fc",
          300: "#67e8f9",
          400: "#22d3ee",
          500: "#06b6d4",
          600: "#0891b2",
          700: "#0e7490",
          800: "#155e75",
          900: "#164e63",
        },
        dark: {
          50: "var(--c-dark-50)",
          100: "var(--c-dark-100)",
          200: "var(--c-dark-200)",
          300: "var(--c-dark-300)",
          400: "var(--c-dark-400)",
          500: "var(--c-dark-500)",
          600: "var(--c-dark-600)",
          700: "var(--c-dark-700)",
          800: "var(--c-dark-800)",
          900: "var(--c-dark-900)",
          950: "var(--c-dark-950)",
        },
      },
      fontFamily: {
        sans: ["Inter", "system-ui", "sans-serif"],
        mono: ["JetBrains Mono", "monospace"],
      },
    },
  },
  plugins: [],
};
