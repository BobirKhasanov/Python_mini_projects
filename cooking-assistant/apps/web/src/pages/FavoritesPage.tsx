import { useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { RecipeCardView } from "../components/ui/RecipeCard";
import type { RecipeCard } from "../types/api";

export function FavoritesPage() {
  const { t } = useTranslation();
  const favorites = useQuery({
    queryKey: ["favorites"],
    queryFn: () => api.get<RecipeCard[]>("/api/v1/favorites"),
  });
  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("profile.favorites")}</h1>
      <div className="mt-4 grid gap-4">
        {favorites.data?.map((recipe) => (
          <RecipeCardView key={recipe.id} recipe={recipe} />
        ))}
      </div>
    </div>
  );
}
