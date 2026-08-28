export const LANGUAGES = ["uz", "ru", "en"] as const;
export type Language = (typeof LANGUAGES)[number];

export const MEAL_TYPES = ["breakfast", "lunch", "dinner", "dessert"] as const;
export const CATEGORIES = [
  { slug: "uzbek", emoji: "🇺🇿", query: { cuisine: "uzbek" } },
  { slug: "quick", emoji: "⚡", query: { tag: "quick" } },
  { slug: "meat", emoji: "🍗", query: { tag: "meat" } },
  { slug: "healthy", emoji: "🥗", query: { tag: "healthy" } },
  { slug: "budget", emoji: "💰", query: { tag: "budget" } },
  { slug: "popular", emoji: "⭐", query: { tag: "popular" } },
] as const;
