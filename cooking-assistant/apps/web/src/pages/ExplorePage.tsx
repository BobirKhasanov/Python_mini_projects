import { useQuery } from "@tanstack/react-query";
import { Link, useSearchParams } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { RecipeCardView } from "../components/ui/RecipeCard";
import type { RecipeCard } from "../types/api";

type RecipeListOut = { items: RecipeCard[] };

export function ExplorePage() {
  const { t } = useTranslation();
  const [params, setParams] = useSearchParams();
  const search = params.get("search") ?? "";
  const tag = params.get("tag") ?? "";
  const cuisine = params.get("cuisine") ?? "";
  const query = new URLSearchParams();
  if (search) query.set("search", search);
  if (tag) query.set("tag", tag);
  if (cuisine) query.set("cuisine", cuisine);
  query.set("limit", "30");

  const recipes = useQuery({
    queryKey: ["recipes", search, tag, cuisine],
    queryFn: () => api.get<RecipeListOut>(`/api/v1/recipes?${query.toString()}`),
  });

  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("explore.title")}</h1>
      <input
        value={search}
        onChange={(event) => {
          const next = new URLSearchParams(params);
          if (event.target.value) next.set("search", event.target.value);
          else next.delete("search");
          setParams(next);
        }}
        placeholder={t("explore.search")}
        className="mt-4 w-full rounded-2xl bg-[var(--app-secondary)] px-4 py-3 outline-none"
      />
      <Link
        to="/inventory"
        className="mt-3 block rounded-2xl bg-[var(--app-button)] px-4 py-3 text-center font-bold text-[var(--app-button-text)]"
      >
        {t("explore.whatCanICook")}
      </Link>
      <div className="mt-5 grid gap-4">
        {recipes.data?.items.length === 0 ? (
          <p className="text-[var(--app-hint)]">{t("explore.empty")}</p>
        ) : (
          recipes.data?.items.map((recipe) => <RecipeCardView key={recipe.id} recipe={recipe} />)
        )}
      </div>
    </div>
  );
}
