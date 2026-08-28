import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { formatDuration } from "../../lib/format";
import type { RecipeCard } from "../../types/api";

export function RecipeCardView({ recipe }: { recipe: RecipeCard }) {
  const { t } = useTranslation();
  return (
    <Link
      to={`/recipes/${recipe.slug}`}
      className="block overflow-hidden rounded-3xl bg-[var(--app-secondary)] shadow-card"
    >
      <div className="relative h-40 w-full bg-gradient-to-br from-orange-200 to-amber-100">
        {recipe.image_url ? (
          <img src={recipe.image_url} alt="" className="h-full w-full object-cover" loading="lazy" />
        ) : null}
        {recipe.is_favorite ? <span className="absolute right-3 top-3 text-xl">❤️</span> : null}
      </div>
      <div className="p-4">
        <p className="text-lg font-extrabold leading-tight">{recipe.name}</p>
        <p className="mt-1 text-sm text-[var(--app-hint)]">{recipe.cuisine}</p>
        <div className="mt-3 flex gap-2 text-xs font-bold text-[var(--app-hint)]">
          <span>⏱ {formatDuration(recipe.total_time_minutes, t)}</span>
          <span>🔥 {t(`recipe.${recipe.difficulty}`)}</span>
        </div>
      </div>
    </Link>
  );
}
