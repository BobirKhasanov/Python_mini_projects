import { useMutation, useQuery } from "@tanstack/react-query";
import { useEffect, useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router-dom";

import { api } from "../api/client";
import { RecipeCardView } from "../components/ui/RecipeCard";
import type { Ingredient, Suggestion } from "../types/api";

export function InventoryPage() {
  const { t } = useTranslation();
  const ingredients = useQuery({
    queryKey: ["ingredients"],
    queryFn: () => api.get<Ingredient[]>("/api/v1/ingredients"),
  });
  const saved = useQuery({
    queryKey: ["inventory"],
    queryFn: () => api.get<{ ingredient_ids: number[] }>("/api/v1/inventory"),
  });
  const [selected, setSelected] = useState<Set<number>>(new Set());
  useEffect(() => {
    if (saved.data) setSelected(new Set(saved.data.ingredient_ids));
  }, [saved.data]);

  const suggestions = useQuery({
    queryKey: ["suggestions", Array.from(selected).sort().join(",")],
    queryFn: () => api.get<Suggestion[]>("/api/v1/suggestions"),
    enabled: saved.isSuccess,
  });

  const persist = useMutation({
    mutationFn: () => api.post("/api/v1/inventory", { ingredient_ids: Array.from(selected) }),
    onSuccess: () => void suggestions.refetch(),
  });

  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("inventory.title")}</h1>
      <p className="mt-2 text-sm text-[var(--app-hint)]">{t("inventory.subtitle")}</p>
      <div className="mt-4 flex flex-wrap gap-2">
        {ingredients.data?.map((item) => {
          const on = selected.has(item.id);
          return (
            <button
              key={item.id}
              onClick={() => {
                const next = new Set(selected);
                if (on) next.delete(item.id);
                else next.add(item.id);
                setSelected(next);
              }}
              className={`rounded-full px-3 py-2 text-sm font-bold ${
                on ? "bg-[var(--app-button)] text-white" : "bg-[var(--app-secondary)]"
              }`}
            >
              {item.emoji} {item.name}
            </button>
          );
        })}
      </div>
      <button
        onClick={() => persist.mutate()}
        className="mt-5 w-full rounded-2xl bg-[var(--app-button)] py-3 font-bold text-white"
      >
        {t("inventory.save")}
      </button>
      <div className="mt-6 space-y-4">
        {suggestions.data?.map((row) => (
          <div key={row.recipe.id}>
            <p className="mb-2 text-sm font-bold text-[var(--app-hint)]">
              {t("inventory.available", { percent: Math.round(row.percentage) })}
              {row.missing.length ? ` · ${t("inventory.missing")}: ${row.missing.map((item) => item.name).join(", ")}` : ""}
            </p>
            <RecipeCardView recipe={row.recipe} />
          </div>
        ))}
      </div>
      <Link to="/explore" className="mt-6 block text-center font-bold text-[var(--app-link)]">
        {t("explore.title")}
      </Link>
    </div>
  );
}
