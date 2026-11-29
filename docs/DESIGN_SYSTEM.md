# DESIGN_SYSTEM — Pulse

Accent `#14B8A6`; light bg #F8FAFC / surface #FFFFFF / text #0F172A / muted #64748B / border #E2E8F0;
dark bg #0B1020 / surface #131B2D / text #E5E7EB / muted #94A3B8 / border #293449.
Semantic ok #15803D / warn #B45309 / err #B91C1C (AA pairs); never color alone — badges carry text.
Type: Inter/system 12/14/16/20/24; mono for ticks/lots/ids/hashes. Spacing 4/8/12/16/24/32/48; radius 10; charts via lightweight-charts (real data; vendor attribution table documented in STATUS).
Components (`app/components/ui.tsx`): Badge, ErrorPanel (role=alert), Empty, CommitField (Enter/blur commit — avoids the per-keystroke race found in 05).
Nav: sidebar 240px, `aria-current`, skip link, focus-visible ring, reduced-motion kill-switch.
