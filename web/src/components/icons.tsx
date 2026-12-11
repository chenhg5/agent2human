// Small hand-drawn icons on a 16px grid with a 1.25px stroke (lucide covers the rest).

/** Show or hide the sidebar: a window with its left pane marked. */
export function IconSidebar({ size = 16 }: { size?: number }) {
  return <svg width={size} height={size} viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.25" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">
    <rect x="1.6" y="2.6" width="12.8" height="10.8" rx="2.6" />
    <rect x="3.9" y="4.9" width="1.9" height="6.2" rx="0.95" fill="currentColor" stroke="none" />
  </svg>
}
