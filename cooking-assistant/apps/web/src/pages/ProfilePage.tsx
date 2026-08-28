import { useMutation } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { useAuth } from "../hooks/useAuth";
import { LANGUAGES } from "../lib/constants";

export function ProfilePage() {
  const { t, i18n } = useTranslation();
  const { user, refresh } = useAuth();
  const update = useMutation({
    mutationFn: (body: Record<string, unknown>) => api.patch("/api/v1/me", body),
    onSuccess: async (_, body) => {
      if (typeof body.language === "string") {
        await i18n.changeLanguage(body.language);
        localStorage.setItem("ca_lang", body.language);
      }
      await refresh();
    },
  });

  if (!user) return null;

  return (
    <div className="safe-bottom px-4 pt-6">
      <h1 className="text-2xl font-extrabold">{t("profile.title")}</h1>
      <p className="mt-2 text-lg font-bold">
        {user.first_name} {user.last_name}
      </p>
      <p className="text-sm text-[var(--app-hint)]">@{user.username ?? "telegram"}</p>

      <h2 className="mb-2 mt-8 text-sm font-extrabold uppercase text-[var(--app-hint)]">{t("profile.language")}</h2>
      <div className="flex gap-2">
        {LANGUAGES.map((language) => (
          <button
            key={language}
            onClick={() => update.mutate({ language })}
            className={`rounded-full px-4 py-2 font-bold ${
              user.language === language ? "bg-[var(--app-button)] text-white" : "bg-[var(--app-secondary)]"
            }`}
          >
            {language.toUpperCase()}
          </button>
        ))}
      </div>

      <h2 className="mb-2 mt-8 text-sm font-extrabold uppercase text-[var(--app-hint)]">{t("profile.notifications")}</h2>
      {(
        [
          ["notifications_enabled", "profile.notifications"],
          ["timer_notifications", "profile.timerNotifications"],
          ["meal_plan_reminders", "profile.mealReminders"],
          ["shopping_reminders", "profile.shoppingReminders"],
        ] as const
      ).map(([field, label]) => (
        <label key={field} className="mb-2 flex items-center justify-between rounded-2xl bg-[var(--app-secondary)] px-4 py-3">
          <span className="font-bold">{t(label)}</span>
          <input
            type="checkbox"
            checked={Boolean(user[field])}
            onChange={(event) => update.mutate({ [field]: event.target.checked })}
          />
        </label>
      ))}

      <Link to="/favorites" className="mt-6 block rounded-2xl bg-[var(--app-secondary)] px-4 py-4 font-extrabold">
        ❤️ {t("profile.favorites")}
      </Link>
      {user.is_admin ? (
        <Link to="/admin" className="mt-3 block rounded-2xl bg-[var(--app-secondary)] px-4 py-4 font-extrabold">
          🛠 {t("profile.admin")}
        </Link>
      ) : null}
      <p className="mt-6 text-sm text-[var(--app-hint)]">{t("profile.themeHint")}</p>
    </div>
  );
}
