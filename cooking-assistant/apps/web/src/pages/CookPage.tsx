import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { useTranslation } from "react-i18next";

import { api } from "../api/client";
import { formatClock } from "../lib/format";
import { haptic } from "../lib/telegram";
import type { CookingSession, RecipeDetail, Timer } from "../types/api";

function liveRemaining(timer: Timer, now: number): number {
  if (timer.status === "running" && timer.ends_at) {
    return Math.max(0, new Date(timer.ends_at).getTime() - now);
  }
  return timer.remaining_ms;
}

export function CookPage() {
  const { sessionId = "" } = useParams();
  const { t } = useTranslation();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [now, setNow] = useState(Date.now());

  const session = useQuery({
    queryKey: ["session", sessionId],
    queryFn: () => api.get<CookingSession>(`/api/v1/cooking-sessions/${sessionId}`),
    refetchInterval: 4000,
  });

  const recipe = useQuery({
    queryKey: ["recipe", session.data?.recipe_slug, session.data?.servings],
    enabled: Boolean(session.data),
    queryFn: () =>
      api.get<RecipeDetail>(`/api/v1/recipes/${session.data!.recipe_slug}?servings=${session.data!.servings}`),
  });

  useEffect(() => {
    const id = window.setInterval(() => setNow(Date.now()), 250);
    return () => window.clearInterval(id);
  }, []);

  const next = useMutation({
    mutationFn: () => api.post<CookingSession>(`/api/v1/cooking-sessions/${sessionId}/next`),
    onSuccess: (data) => {
      haptic("success");
      queryClient.setQueryData(["session", sessionId], data);
    },
  });

  const timerMut = useMutation({
    mutationFn: (payload: { path: string; body?: unknown }) =>
      api.post<CookingSession>(payload.path, payload.body),
    onSuccess: (data) => queryClient.setQueryData(["session", sessionId], data),
  });

  const step = useMemo(() => {
    if (!recipe.data || !session.data) return null;
    return recipe.data.steps.find((item) => item.step_number === session.data.current_step) ?? null;
  }, [recipe.data, session.data]);

  if (!session.data || !recipe.data || !step) {
    return <div className="p-6">{t("common.loading")}</div>;
  }

  const finished = session.data.status === "completed";
  const stepTimer = session.data.timers.find((item) => item.step_id === step.id);
  const remaining = stepTimer ? liveRemaining(stepTimer, now) : 0;
  const timerDone = Boolean(stepTimer && stepTimer.status !== "cancelled" && remaining === 0);

  if (finished) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center px-6 text-center">
        <p className="text-5xl">🍽️</p>
        <h1 className="mt-4 text-3xl font-extrabold">{t("cook.done")}</h1>
        <button onClick={() => navigate("/")} className="mt-6 rounded-2xl bg-[var(--app-button)] px-6 py-3 font-bold text-white">
          {t("cook.backHome")}
        </button>
      </div>
    );
  }

  return (
    <div className="flex min-h-screen flex-col px-5 pb-8 pt-10">
      <p className="text-xs font-extrabold tracking-[0.2em] text-[var(--app-hint)]">
        {t("cook.stepOf", { current: session.data.current_step, total: session.data.total_steps })}
      </p>
      <h1 className="mt-3 text-3xl font-extrabold leading-tight">{step.title}</h1>
      <p className="mt-4 text-lg leading-relaxed">{step.description}</p>

      {step.timer_required && step.duration_seconds ? (
        <div className="mt-8 rounded-[28px] bg-[var(--app-secondary)] p-5">
          {timerDone ? (
            <>
              <p className="text-2xl font-extrabold">{t("cook.timerFinished")}</p>
              <p className="mt-2 text-[var(--app-hint)]">{t("cook.checkDish")}</p>
            </>
          ) : (
            <>
              <p className="text-5xl font-black tabular-nums">{formatClock(stepTimer ? remaining : step.duration_seconds * 1000)}</p>
              <p className="mt-1 text-sm font-bold text-[var(--app-hint)]">{t("cook.remaining")}</p>
            </>
          )}
          <div className="mt-4 flex flex-wrap gap-2">
            {!stepTimer || stepTimer.status === "cancelled" || stepTimer.status === "completed" ? (
              <button
                className="rounded-2xl bg-[var(--app-button)] px-4 py-3 font-bold text-white"
                onClick={() =>
                  timerMut.mutate({
                    path: `/api/v1/cooking-sessions/${sessionId}/timers`,
                    body: { step_id: step.id },
                  })
                }
              >
                ▶ {t("cook.startTimer")}
              </button>
            ) : null}
            {stepTimer?.status === "running" ? (
              <button
                className="rounded-2xl bg-[var(--app-bg)] px-4 py-3 font-bold"
                onClick={() => timerMut.mutate({ path: `/api/v1/timers/${stepTimer.id}/pause` })}
              >
                {t("cook.pause")}
              </button>
            ) : null}
            {stepTimer?.status === "paused" ? (
              <button
                className="rounded-2xl bg-[var(--app-button)] px-4 py-3 font-bold text-white"
                onClick={() => timerMut.mutate({ path: `/api/v1/timers/${stepTimer.id}/resume` })}
              >
                {t("cook.resume")}
              </button>
            ) : null}
            {stepTimer && stepTimer.status !== "cancelled" && stepTimer.status !== "completed" ? (
              <button
                className="rounded-2xl px-4 py-3 font-bold text-[var(--app-hint)]"
                onClick={() => timerMut.mutate({ path: `/api/v1/timers/${stepTimer.id}/cancel` })}
              >
                {t("cook.cancel")}
              </button>
            ) : null}
          </div>
        </div>
      ) : null}

      <div className="mt-auto pt-10">
        {session.data.timers
          .filter((item) => item.status === "running" || item.status === "paused")
          .map((timer) => (
            <div key={timer.id} className="mb-2 flex justify-between rounded-2xl bg-[var(--app-secondary)] px-4 py-3">
              <span className="font-bold">{timer.name}</span>
              <span className="font-black tabular-nums">{formatClock(liveRemaining(timer, now))}</span>
            </div>
          ))}
        <button
          onClick={() => next.mutate()}
          className="mt-4 w-full rounded-2xl bg-[var(--app-button)] py-4 text-lg font-extrabold text-white"
        >
          {session.data.current_step >= session.data.total_steps ? t("cook.finish") : t("cook.next")}
        </button>
      </div>
    </div>
  );
}
