import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { RecipeCardView } from "../components/ui/RecipeCard";
import { useAuth } from "../hooks/useAuth";
import { CATEGORIES } from "../lib/constants";
import type { RecipeCard } from "../types/api";

type RecipeListOut = { items: RecipeCard[]; total: number };

export function HomePage() {
  const { t } = useTranslation();
  const { user } = useAuth();
  const popular = useQuery({
    queryKey: ["recipes", "popular"],
    queryFn: () => api.get<RecipeListOut>("/api/v1/recipes?tag=popular&limit=8"),
  });

  const meals = [
    { key: "breakfast", emoji: "🥐", tag: "breakfast" },
    { key: "lunch", emoji: "🍲", tag: "lunch" },
    { key: "dinner", emoji: "🍖", tag: "dinner" },
    { key: "dessert", emoji: "🍯", tag: "dessert" },
  ] as const;

  return (
    <div className="safe-bottom px-4 pt-6">
      <p className="text-2xl font-extrabold">{t("home.hello", { name: user?.first_name ?? "" })}</p>
      <div className="mt-5 rounded-[28px] bg-[var(--app-button)] p-5 text-[var(--app-button-text)] shadow-card">
        <p className="text-xl font-extrabold leading-snug">{t("home.cta")}</p>
        <div className="mt-4 grid grid-cols-4 gap-2">
          {meals.map((meal) => (
            <Link
              key={meal.key}
              to={`/explore?tag=${meal.tag}`}
              className="rounded-2xl bg-white/15 px-1 py-3 text-center text-[11px] font-bold"
            >
              <div className="text-lg">{meal.emoji}</div>
              {t(`home.${meal.key}`)}
            </Link>
          ))}
        </div>
      </div>

      <h2 className="mb-3 mt-8 text-sm font-extrabold uppercase tracking-wide text-[var(--app-hint)]">
        {t("home.categories")}
      </h2>
      <div className="flex gap-2 overflow-x-auto pb-2">
        {CATEGORIES.map((category) => {
          const params = new URLSearchParams(category.query).toString();
          return (
            <Link
              key={category.slug}
              to={`/explore?${params}`}
              className="shrink-0 rounded-full bg-[var(--app-secondary)] px-4 py-2 text-sm font-bold"
            >
              {category.emoji} {t(`category.${category.slug}`)}
            </Link>
          );
        })}
      </div>

      <div className="mt-8 flex items-end justify-between">
        <h2 className="text-xl font-extrabold">{t("home.popular")}</h2>
        <Link to="/explore" className="text-sm font-bold text-[var(--app-link)]">
          {t("home.seeAll")}
        </Link>
      </div>
      <div className="mt-4 grid gap-4">
        {popular.data?.items.map((recipe) => (
          <RecipeCardView key={recipe.id} recipe={recipe} />
        ))}
      </div>
    </div>
  );
}
