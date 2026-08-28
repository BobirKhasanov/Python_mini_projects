export function getWebApp(): TelegramWebApp | undefined {
  return window.Telegram?.WebApp;
}

export function haptic(kind: "light" | "success" | "error" = "light"): void {
  const haptic = getWebApp()?.HapticFeedback;
  if (!haptic) return;
  if (kind === "success" || kind === "error") {
    haptic.notificationOccurred(kind);
    return;
  }
  haptic.impactOccurred("light");
}

export function applyTelegramTheme(): void {
  const app = getWebApp();
  const root = document.documentElement;
  const params = app?.themeParams ?? {};
  root.style.setProperty("--app-bg", params.bg_color || "#fff8f1");
  root.style.setProperty("--app-text", params.text_color || "#2c2118");
  root.style.setProperty("--app-hint", params.hint_color || "#8d735f");
  root.style.setProperty("--app-button", params.button_color || "#c2410c");
  root.style.setProperty("--app-button-text", params.button_text_color || "#ffffff");
  root.style.setProperty("--app-secondary", params.secondary_bg_color || "#f6e6d4");
  root.style.setProperty("--app-link", params.link_color || "#ea580c");
  document.body.style.background = "var(--app-bg)";
  document.body.style.color = "var(--app-text)";
}
