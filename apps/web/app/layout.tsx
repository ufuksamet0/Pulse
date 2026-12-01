import AccessBar from "./_product/AccessBar";
import "./_product/product.css";
import type { ReactNode } from "react";
import "./globals.css";
import Nav from "./components/nav";

export const metadata = {
  title: "Pulse — deterministic market simulation",
  description: "Integer-tick matching, balanced ledger, seeded replay. Synthetic fills, no live money.",
};

const NAV = [
  { href: "/simulations", label: "Simulation setup" },
  { href: "/", label: "Terminal" },
  { href: "/portfolio", label: "Portfolio" },
  { href: "/ledger", label: "Ledger" },
  { href: "/backtests", label: "Backtests" },
  { href: "/risk", label: "Risk" },
  { href: "/models", label: "Models" },
];

export default function RootLayout({ children }: { children: ReactNode }) {
  return (
    <html lang="en">
      <body>
        <a className="skip" href="#main">Skip to content</a>
        <div className="shell">
          <aside className="side">
            <div className="brand"><span className="dot" aria-hidden="true" />Pulse</div>
            <Nav items={NAV} />
          </aside>
          <main id="main" className="main"><AccessBar />{children}</main>
        </div>
      </body>
    </html>
  );
}
