import { NavLink, useLocation } from "react-router-dom";
import { useTranslation } from "react-i18next";

const items = [
  { to: "/", key: "home", icon: "🏠" },
  { to: "/explore", key: "explore", icon: "🔎" },
  { to: "/plan", key: "plan", icon: "📅" },
  { to: "/shopping", key: "shopping", icon: "🛒" },
  { to: "/profile", key: "profile", icon: "👤" },
] as const;

export function BottomNav() {
  const { t } = useTranslation();
  const location = useLocation();
  if (location.pathname.startsWith("/cook")) {
    return null;
  }
  return (
    <nav className="fixed bottom-0 left-0 right-0 z-30 border-t border-black/5 bg-[var(--app-bg)]/95 backdrop-blur">
      <div className="mx-auto grid max-w-lg grid-cols-5 px-2 pb-[env(safe-area-inset-bottom)] pt-2">
        {items.map((item) => (
          <NavLink
            key={item.to}
            to={item.to}
            className={({ isActive }) =>
              `flex flex-col items-center gap-0.5 rounded-2xl py-2 text-[11px] font-bold ${
                isActive ? "text-[var(--app-button)]" : "text-[var(--app-hint)]"
              }`
            }
          >
            <span className="text-lg">{item.icon}</span>
            {t(`nav.${item.key}`)}
          </NavLink>
        ))}
      </div>
    </nav>
  );
}
