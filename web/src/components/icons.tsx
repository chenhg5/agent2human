// Small hand-drawn icons on a 16px grid with a 1.25px stroke, round ends, for
// the app's own chrome (sidebar, top bar, theme). Lucide covers the rest.
import type { ReactNode } from "react"

type Props = { size?: number; className?: string }

function Icon({ size = 16, className, children }: Props & { children: ReactNode }) {
  return <svg className={`a2h-icon ${className ?? ""}`} width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor"
    strokeWidth="1.25" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{children}</svg>
}

/** Show or hide the sidebar: a window with its left pane marked. */
export const IconSidebar = (p: Props) => <Icon {...p}>
  <rect x="1.6" y="2.6" width="12.8" height="10.8" rx="2.6" />
  <rect x="3.9" y="4.9" width="1.9" height="6.2" rx="0.95" fill="currentColor" stroke="none" />
</Icon>

/** Home: a house with its door. */
export const IconHome = (p: Props) => <Icon {...p}>
  <path d="M2.6 7.1 8 2.7l5.4 4.4v5.3a1.2 1.2 0 0 1-1.2 1.2H3.8a1.2 1.2 0 0 1-1.2-1.2Z" />
  <path d="M6.5 13.6v-3a1.5 1.5 0 0 1 3 0v3" />
</Icon>

/** To do: a tray things land in. */
export const IconTray = (p: Props) => <Icon {...p}>
  <path d="M2.4 8.8 4.2 3.9a1.2 1.2 0 0 1 1.1-.8h5.4a1.2 1.2 0 0 1 1.1.8l1.8 4.9v3.5a1.3 1.3 0 0 1-1.3 1.3H3.7a1.3 1.3 0 0 1-1.3-1.3Z" />
  <path d="M2.5 8.8h3.1l.7 1.5h3.4l.7-1.5h3.1" />
</Icon>

/** People: one in front, one behind. */
export const IconPeople = (p: Props) => <Icon {...p}>
  <circle cx="6.1" cy="5.6" r="2.3" />
  <path d="M2.2 13.3c.4-2.3 1.9-3.6 3.9-3.6s3.5 1.3 3.9 3.6" />
  <path d="M10.4 3.5a2.1 2.1 0 0 1 0 4.1" />
  <path d="M11.6 9.9c1.2.4 2 1.5 2.3 3.2" />
</Icon>

/** Rules: a page of lines. */
export const IconRules = (p: Props) => <Icon {...p}>
  <rect x="3" y="2.2" width="10" height="11.6" rx="2" />
  <path d="M5.7 5.5h4.6M5.7 8h4.6M5.7 10.5h2.6" />
</Icon>

/** Messages: a speech bubble. */
export const IconMessage = (p: Props) => <Icon {...p}>
  <path d="M2.6 4.9a2.1 2.1 0 0 1 2.1-2.1h6.6a2.1 2.1 0 0 1 2.1 2.1v4.5a2.1 2.1 0 0 1-2.1 2.1H7l-2.9 2.2v-2.3a2.1 2.1 0 0 1-1.5-2Z" />
</Icon>

/** Settings: two sliders. */
export const IconSettings = (p: Props) => <Icon {...p}>
  <path d="M2.6 5.2h5.2M11.6 5.2h1.8M2.6 10.8h1.8M8.2 10.8h5.2" />
  <circle cx="9.7" cy="5.2" r="1.7" /><circle cx="6.3" cy="10.8" r="1.7" />
</Icon>

/** Search: a lens. */
export const IconSearch = (p: Props) => <Icon {...p}>
  <circle cx="7.1" cy="7.1" r="4.3" /><path d="m10.3 10.3 3.2 3.2" />
</Icon>

/** Follow the system: a screen. */
export const IconSystem = (p: Props) => <Icon {...p}>
  <rect x="2" y="2.9" width="12" height="8.4" rx="1.8" /><path d="M6 13.4h4M8 11.3v2.1" />
</Icon>

/** Light: a sun. */
export const IconSun = (p: Props) => <Icon {...p}>
  <circle cx="8" cy="8" r="2.7" />
  <path d="M8 1.8v1.1M8 13.1v1.1M1.8 8h1.1M13.1 8h1.1M3.6 3.6l.8.8M11.6 11.6l.8.8M3.6 12.4l.8-.8M11.6 4.4l.8-.8" />
</Icon>

/** Dark: a moon. */
export const IconMoon = (p: Props) => <Icon {...p}>
  <path d="M13.2 9.7A5.4 5.4 0 0 1 6.3 2.8a5.4 5.4 0 1 0 6.9 6.9Z" />
</Icon>

/** A rating star with softened points; filled for a set step, outlined for an empty one. */
export const IconStar = ({ filled = false, ...p }: Props & { filled?: boolean }) => <Icon {...p}>
  <path d="M8 2.3 9.62 6.28l4.28.3-3.28 2.77 1.02 4.17L8 11.25l-3.64 2.27 1.02-4.17L2.1 6.58l4.28-.3Z" fill={filled ? "currentColor" : "none"} />
</Icon>
