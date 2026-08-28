import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";

type AdminRecipe = {
  id: number;
  slug: string;
  is_published: boolean;
  difficulty: string;
  names: Record<string, string>;
};

export function AdminPage() {
  const { t } = useTranslation();
  const recipes = useQuery({
    queryKey: ["admin-recipes"],
    queryFn: () => api.get<AdminRecipe[]>("/api/v1/admin/recipes"),
  });
  const publish = useMutation({
    mutationFn: (row: AdminRecipe) =>
      api.post(`/api/v1/admin/recipes/${row.id}/publish?published=${!row.is_published}`),
    onSuccess: () => void recipes.refetch(),
  });

  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("admin.title")}</h1>
      <div className="mt-4 space-y-3">
        {recipes.data?.map((row) => (
          <div key={row.id} className="rounded-3xl bg-[var(--app-secondary)] p-4">
            <p className="font-extrabold">{row.names.uz ?? row.slug}</p>
            <p className="text-sm text-[var(--app-hint)]">
              {row.slug} · {row.is_published ? t("admin.published") : t("admin.draft")}
            </p>
            <button
              className="mt-3 rounded-2xl bg-[var(--app-button)] px-4 py-2 font-bold text-white"
              onClick={() => publish.mutate(row)}
            >
              {row.is_published ? t("admin.unpublish") : t("admin.publish")}
            </button>
          </div>
        ))}
      </div>
    </div>
  );
}
