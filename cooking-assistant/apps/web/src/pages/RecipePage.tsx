import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { formatDuration } from "../lib/format";
import { haptic } from "../lib/telegram";
import type { CookingSession, RecipeDetail } from "../types/api";

export function RecipePage() {
  const { slug = "" } = useParams();
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [servings, setServings] = useState<number | null>(null);
  const [added, setAdded] = useState(false);

  const recipe = useQuery({
    queryKey: ["recipe", slug, servings],
    queryFn: () => {
      const q = servings ? `?servings=${servings}` : "";
      return api.get<RecipeDetail>(`/api/v1/recipes/${slug}${q}`);
    },
  });

  const favorite = useMutation({
    mutationFn: async () => {
      if (!recipe.data) return;
      if (recipe.data.is_favorite) {
        await api.delete(`/api/v1/recipes/${recipe.data.id}/favorite`);
      } else {
        await api.post(`/api/v1/recipes/${recipe.data.id}/favorite`);
      }
    },
    onSuccess: () => {
      haptic("success");
      void queryClient.invalidateQueries({ queryKey: ["recipe", slug] });
    },
  });

  const shop = useMutation({
    mutationFn: async () => {
      if (!recipe.data) return;
      await api.post("/api/v1/shopping-lists/from-recipe", {
        recipe_id: recipe.data.id,
        servings: recipe.data.servings,
      });
    },
    onSuccess: () => {
      setAdded(true);
      haptic("success");
    },
  });

  const start = useMutation({
    mutationFn: async () => {
      if (!recipe.data) return;
      return api.post<CookingSession>("/api/v1/cooking-sessions", {
        recipe_id: recipe.data.id,
        servings: recipe.data.servings,
      });
    },
    onSuccess: (session) => {
      if (session) navigate(`/cook/${session.id}`);
    },
  });

  if (!recipe.data) {
    return <div className="p-6 text-[var(--app-hint)]">{t("common.loading")}</div>;
  }
  const data = recipe.data;
  const currentServings = servings ?? data.servings;

  return (
    <div className="safe-bottom pb-8">
      <div className="h-56 bg-[var(--app-secondary)]">
        {data.image_url ? <img src={data.image_url} alt="" className="h-full w-full object-cover" /> : null}
      </div>
      <div className="px-4 pt-5">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h1 className="text-3xl font-extrabold">{data.name}</h1>
            <p className="mt-1 text-[var(--app-hint)]">{data.cuisine}</p>
          </div>
          <button onClick={() => favorite.mutate()} className="rounded-full bg-[var(--app-secondary)] px-4 py-2 font-bold">
            {data.is_favorite ? `❤️ ${t("recipe.saved")}` : `♡ ${t("recipe.save")}`}
          </button>
        </div>
        <div className="mt-4 flex flex-wrap gap-3 text-sm font-bold">
          <span>⏱ {formatDuration(data.total_time_minutes, t)}</span>
          <span>👨‍👩‍👧 {currentServings}</span>
          <span>🔥 {t(`recipe.${data.difficulty}`)}</span>
        </div>
        <p className="mt-4 text-[15px] leading-relaxed text-[var(--app-hint)]">{data.description}</p>

        <div className="mt-6 flex items-center justify-between rounded-3xl bg-[var(--app-secondary)] px-4 py-3">
          <span className="font-bold">{t("recipe.servings")}</span>
          <div className="flex items-center gap-3">
            <button
              className="h-10 w-10 rounded-full bg-[var(--app-bg)] text-xl font-black"
              onClick={() => setServings(Math.max(1, currentServings - 1))}
            >
              −
            </button>
            <span className="w-6 text-center text-lg font-extrabold">{currentServings}</span>
            <button
              className="h-10 w-10 rounded-full bg-[var(--app-bg)] text-xl font-black"
              onClick={() => setServings(Math.min(24, currentServings + 1))}
            >
              +
            </button>
          </div>
        </div>

        <h2 className="mb-3 mt-8 text-xl font-extrabold">{t("recipe.ingredients")}</h2>
        <ul className="space-y-2">
          {data.ingredients.map((item) => (
            <li key={item.ingredient_id} className="flex items-center justify-between rounded-2xl bg-[var(--app-secondary)] px-4 py-3">
              <span>
                {item.emoji} {item.name}
                {item.optional ? <span className="text-xs text-[var(--app-hint)]"> ({t("recipe.optional")})</span> : null}
              </span>
              <span className="font-extrabold">{item.quantity}</span>
            </li>
          ))}
        </ul>

        <button
          onClick={() => shop.mutate()}
          className="mt-4 w-full rounded-2xl bg-[var(--app-secondary)] py-3 font-bold"
        >
          🛒 {added ? t("recipe.addedToShopping") : t("recipe.addToShopping")}
        </button>
        <button
          onClick={() => start.mutate()}
          className="mt-3 w-full rounded-2xl bg-[var(--app-button)] py-4 text-lg font-extrabold text-[var(--app-button-text)]"
        >
          👩‍🍳 {t("recipe.startCooking")}
        </button>
      </div>
    </div>
  );
}
