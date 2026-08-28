import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { api, setToken } from "../api/client";
import { applyTelegramTheme, getWebApp } from "../lib/telegram";
import type { User } from "../types/api";

type AuthState = {
  user: User | null;
  loading: boolean;
  error: string | null;
  refresh: () => Promise<void>;
};

const AuthContext = createContext<AuthState>({
  user: null,
  loading: true,
  error: null,
  refresh: async () => undefined,
});

export function AuthProvider({ children }: { children: ReactNode }) {
  const { i18n } = useTranslation();
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    const boot = async () => {
      applyTelegramTheme();
      const webApp = getWebApp();
      webApp?.ready();
      webApp?.expand();
      try {
        if (webApp?.initData) {
          const result = await api.post<{ access_token: string; user: User }>("/api/v1/auth/telegram", {
            init_data: webApp.initData,
          });
          setToken(result.access_token);
          setUser(result.user);
          await i18n.changeLanguage(result.user.language);
          localStorage.setItem("ca_lang", result.user.language);
        } else {
          const secret = import.meta.env.VITE_DEV_AUTH_SECRET ?? "dev-only-change-me";
          const result = await api.post<{ access_token: string; user: User }>("/api/v1/auth/dev", {
            secret,
            first_name: "Bobir",
            language: localStorage.getItem("ca_lang") ?? "uz",
          });
          setToken(result.access_token);
          setUser(result.user);
          await i18n.changeLanguage(result.user.language);
        }
        setError(null);
      } catch (err) {
        setError(err instanceof Error ? err.message : "auth");
      } finally {
        setLoading(false);
      }
    };
    void boot();
  }, [i18n]);

  const value = useMemo(
    () => ({
      user,
      loading,
      error,
      refresh: async () => {
        const me = await api.get<User>("/api/v1/me");
        setUser(me);
      },
    }),
    [user, loading, error],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthState {
  return useContext(AuthContext);
}
