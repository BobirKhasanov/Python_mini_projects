import { useEffect } from "react";
import { Outlet, useLocation, useNavigate } from "react-router-dom";

import { useAuth } from "../../hooks/useAuth";
import { getWebApp } from "../../lib/telegram";
import { BottomNav } from "./BottomNav";

export function AppShell() {
  const { loading, error } = useAuth();
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    const back = getWebApp()?.BackButton;
    if (!back) return;
    const nested = location.pathname !== "/";
    const onBack = () => navigate(-1);
    if (nested) {
      back.show();
      back.onClick(onBack);
    } else {
      back.hide();
    }
    return () => {
      back.offClick(onBack);
      back.hide();
    };
  }, [location.pathname, navigate]);

  if (loading) {
    return <div className="flex min-h-screen items-center justify-center text-[var(--app-hint)]">…</div>;
  }
  if (error) {
    return (
      <div className="flex min-h-screen flex-col items-center justify-center gap-3 px-6 text-center">
        <p className="text-lg font-extrabold">Mini App</p>
        <p className="text-sm text-[var(--app-hint)]">{error}</p>
      </div>
    );
  }

  return (
    <div className="mx-auto min-h-screen max-w-lg">
      <Outlet />
      <BottomNav />
    </div>
  );
}
