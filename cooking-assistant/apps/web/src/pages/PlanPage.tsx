import { useMutation, useQuery } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { addDays, mondayOf } from "../lib/format";
import type { MealPlan, RecipeCard } from "../types/api";

const SLOTS = ["breakfast", "lunch", "dinner"] as const;

export function PlanPage() {
  const { t } = useTranslation();
  const start = mondayOf(new Date());
  const days = useMemo(() => Array.from({ length: 7 }, (_, index) => addDays(start, index)), [start]);
  const [picker, setPicker] = useState<{ date: string; meal: string } | null>(null);

  const plans = useQuery({
    queryKey: ["plans", start],
    queryFn: () => api.get<MealPlan[]>(`/api/v1/meal-plans?start=${start}`),
  });
  const recipes = useQuery({
    queryKey: ["recipes-all"],
    queryFn: () => api.get<{ items: RecipeCard[] }>("/api/v1/recipes?limit=50"),
  });
  const save = useMutation({
    mutationFn: (body: { date: string; meal_type: string; recipe_id: number | null }) =>
      api.post("/api/v1/meal-plans", body),
    onSuccess: () => {
      void plans.refetch();
      setPicker(null);
    },
  });
  const toShop = useMutation({
    mutationFn: () => api.post(`/api/v1/meal-plans/shopping-list?start=${start}`),
  });

  const lookup = new Map(plans.data?.map((row) => [`${row.date}:${row.meal_type}`, row]) ?? []);

  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("plan.title")}</h1>
      <div className="mt-4 space-y-4">
        {days.map((day) => (
          <section key={day} className="rounded-3xl bg-[var(--app-secondary)] p-4">
            <h2 className="font-extrabold">{day}</h2>
            <div className="mt-3 space-y-2">
              {SLOTS.map((slot) => {
                const row = lookup.get(`${day}:${slot}`);
                return (
                  <div key={slot} className="flex items-center justify-between rounded-2xl bg-[var(--app-bg)] px-3 py-2">
                    <div>
                      <p className="text-xs font-bold text-[var(--app-hint)]">{t(`plan.${slot}`)}</p>
                      <p className="font-extrabold">{row?.recipe?.name ?? "—"}</p>
                    </div>
                    <div className="flex gap-2">
                      {row?.recipe ? (
                        <button className="text-xs font-bold" onClick={() => save.mutate({ date: day, meal_type: slot, recipe_id: null })}>
                          {t("plan.clear")}
                        </button>
                      ) : null}
                      <button className="text-sm font-bold text-[var(--app-link)]" onClick={() => setPicker({ date: day, meal: slot })}>
                        {t("plan.choose")}
                      </button>
                    </div>
                  </div>
                );
              })}
            </div>
          </section>
        ))}
      </div>
      <button
        onClick={() => toShop.mutate()}
        className="mt-5 w-full rounded-2xl bg-[var(--app-button)] py-3 font-bold text-white"
      >
        {t("plan.toShopping")}
      </button>
      {toShop.isSuccess ? (
        <Link to="/shopping" className="mt-3 block text-center font-bold text-[var(--app-link)]">
          {t("nav.shopping")}
        </Link>
      ) : null}

      {picker ? (
        <div className="fixed inset-0 z-40 bg-black/40 p-4 pt-16" onClick={() => setPicker(null)}>
          <div className="max-h-[70vh] overflow-y-auto rounded-3xl bg-[var(--app-bg)] p-4" onClick={(event) => event.stopPropagation()}>
            <h3 className="mb-3 font-extrabold">{t("plan.choose")}</h3>
            <div className="space-y-3">
              {recipes.data?.items.map((recipe) => (
                <button
                  key={recipe.id}
                  className="w-full rounded-3xl bg-[var(--app-secondary)] p-4 text-left"
                  onClick={() => save.mutate({ date: picker.date, meal_type: picker.meal, recipe_id: recipe.id })}
                >
                  <p className="font-extrabold">{recipe.name}</p>
                  <p className="text-sm text-[var(--app-hint)]">{recipe.cuisine}</p>
                </button>
              ))}
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}
