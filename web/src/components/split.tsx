// A list beside its details: drag (or use the arrow keys on) the divider to change the
// list's width, remembered per browser. The list stays; only the sidebar folds.
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react"
import { useStrings } from "../strings"

const MIN = 220, MAX = 560

function stored<T>(key: string, fallback: T): T {
  try { const v = localStorage.getItem(key); return v === null ? fallback : JSON.parse(v) as T } catch { return fallback }
}
function store(key: string, value: unknown) {
  try { localStorage.setItem(key, JSON.stringify(value)) } catch { /* private mode: not remembered */ }
}

/** A remembered on/off switch, e.g. whether the sidebar is folded. */
export function useRemembered(key: string, fallback: boolean) {
  const [value, setValue] = useState(() => stored(key, fallback))
  useEffect(() => store(key, value), [key, value])
  return [value, setValue] as const
}

export function SplitView({ id, list, children, className = "" }: { id: string; list: ReactNode; children: ReactNode; className?: string }) {
  const { phrasing } = useStrings()
  const [width, setWidth] = useState(() => stored(`a2h-${id}-width`, 300))
  const drag = useRef<{ x: number; width: number } | undefined>(undefined)
  useEffect(() => store(`a2h-${id}-width`, width), [id, width])
  const clamp = (w: number) => Math.min(MAX, Math.max(MIN, Math.round(w)))
  const onMove = (e: PointerEvent) => { if (drag.current) setWidth(clamp(drag.current.width + e.clientX - drag.current.x)) }
  const onUp = () => { drag.current = undefined; document.body.classList.remove("resizing"); removeEventListener("pointermove", onMove); removeEventListener("pointerup", onUp) }
  return <div className={`contacts-view split-view ${className}`} style={{ "--list-width": `${width}px` } as CSSProperties}>
    <>
      {list}
      <div className="splitter" role="separator" aria-orientation="vertical" aria-label={phrasing("List width", "列表宽度")} tabIndex={0}
        aria-valuemin={MIN} aria-valuemax={MAX} aria-valuenow={width}
        onPointerDown={(e) => { e.preventDefault(); drag.current = { x: e.clientX, width }; document.body.classList.add("resizing"); addEventListener("pointermove", onMove); addEventListener("pointerup", onUp) }}
        onDoubleClick={() => setWidth(300)}
        onKeyDown={(e) => { if (e.key === "ArrowLeft" || e.key === "ArrowRight") { e.preventDefault(); setWidth((w) => clamp(w + (e.key === "ArrowLeft" ? -20 : 20))) } }} />
    </>
    <div className="split-detail">
      {children}
    </div>
  </div>
}
