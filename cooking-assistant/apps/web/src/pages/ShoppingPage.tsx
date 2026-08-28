import { useMutation, useQuery } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { mondayOf } from "../lib/format";
import { haptic } from "../lib/telegram";
import type { ShoppingList } from "../types/api";

export function ShoppingPage() {
  const { t } = useTranslation();
  const lists = useQuery({
    queryKey: ["shopping"],
    queryFn: () => api.get<ShoppingList[]>("/api/v1/shopping-lists"),
  });
  const current = lists.data?.[0];
  const toggle = useMutation({
    mutationFn: (item: { id: number; is_completed: boolean }) =>
      api.post(`/api/v1/shopping-lists/${current!.id}/items/${item.id}/toggle?completed=${!item.is_completed}`),
    onSuccess: () => {
      haptic("light");
      void lists.refetch();
    },
  });
  const fromWeek = useMutation({
    mutationFn: () => api.post(`/api/v1/meal-plans/shopping-list?start=${mondayOf(new Date())}`),
    onSuccess: () => void lists.refetch(),
  });

  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("shopping.title")}</h1>
      <button onClick={() => fromWeek.mutate()} className="mt-3 text-sm font-bold text-[var(--app-link)]">
        {t("shopping.fromWeek")}
      </button>
      <div className="mt-5 space-y-2">
        {!current || current.items.length === 0 ? (
          <p className="text-[var(--app-hint)]">{t("shopping.empty")}</p>
        ) : (
          current.items.map((item) => (
            <button
              key={item.id}
              onClick={() => toggle.mutate(item)}
              className="flex w-full items-center justify-between rounded-2xl bg-[var(--app-secondary)] px-4 py-3 text-left"
            >
              <span className={item.is_completed ? "text-[var(--app-hint)] line-through" : "font-bold"}>
                {item.is_completed ? "☑" : "☐"} {item.emoji} {item.name}
              </span>
              <span className="font-extrabold">{item.quantity}</span>
            </button>
          ))
        )}
      </div>
    </div>
  );
}
