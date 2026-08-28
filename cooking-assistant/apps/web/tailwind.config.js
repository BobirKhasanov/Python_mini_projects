/** @type {import('tailwindcss').Config} */
export default {
  content: ["./index.html", "./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      colors: {
        ink: "var(--app-text)",
        muted: "var(--app-hint)",
        surface: "var(--app-bg)",
        card: "var(--app-secondary)",
        accent: "var(--app-button)",
      },
      fontFamily: {
        sans: ["Nunito", "system-ui", "sans-serif"],
      },
      boxShadow: {
        card: "0 10px 30px rgba(80, 40, 10, 0.08)",
      },
    },
  },
  plugins: [],
};
