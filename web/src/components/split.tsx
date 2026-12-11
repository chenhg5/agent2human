// A list beside its details: drag (or use the arrow keys on) the divider to change the
// list's width, or fold the list away. Both are remembered per browser.
import { useEffect, useRef, useState, type CSSProperties, type ReactNode } from "react"
import { PanelLeftClose, PanelLeftOpen } from "lucide-react"
import { useStrings } from "../strings"
import { Button } from "./ui"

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

export function SplitView({ id, list, children, className = "" }: { id: string; list: (fold: ReactNode) => ReactNode; children: ReactNode; className?: string }) {
  const { phrasing } = useStrings()
  const [width, setWidth] = useState(() => stored(`a2h-${id}-width`, 300))
  const [folded, setFolded] = useRemembered(`a2h-${id}-folded`, false)
  const drag = useRef<{ x: number; width: number } | undefined>(undefined)
  useEffect(() => store(`a2h-${id}-width`, width), [id, width])
  const clamp = (w: number) => Math.min(MAX, Math.max(MIN, Math.round(w)))
  const onMove = (e: PointerEvent) => { if (drag.current) setWidth(clamp(drag.current.width + e.clientX - drag.current.x)) }
  const onUp = () => { drag.current = undefined; document.body.classList.remove("resizing"); removeEventListener("pointermove", onMove); removeEventListener("pointerup", onUp) }
  const fold = <Button className="icon-button fold-list" aria-label={phrasing("Hide the list", "收起列表")} title={phrasing("Hide the list", "收起列表")} onClick={() => setFolded(true)}><PanelLeftClose size={16} /></Button>
  return <div className={`contacts-view split-view ${folded ? "folded" : ""} ${className}`} style={{ "--list-width": `${width}px` } as CSSProperties}>
    {!folded && <>
      {list(fold)}
      <div className="splitter" role="separator" aria-orientation="vertical" aria-label={phrasing("List width", "列表宽度")} tabIndex={0}
        aria-valuemin={MIN} aria-valuemax={MAX} aria-valuenow={width}
        onPointerDown={(e) => { e.preventDefault(); drag.current = { x: e.clientX, width }; document.body.classList.add("resizing"); addEventListener("pointermove", onMove); addEventListener("pointerup", onUp) }}
        onDoubleClick={() => setWidth(300)}
        onKeyDown={(e) => { if (e.key === "ArrowLeft" || e.key === "ArrowRight") { e.preventDefault(); setWidth((w) => clamp(w + (e.key === "ArrowLeft" ? -20 : 20))) } }} />
    </>}
    <div className="split-detail">
      {folded && <Button className="icon-button unfold-list" aria-label={phrasing("Show the list", "展开列表")} title={phrasing("Show the list", "展开列表")} onClick={() => setFolded(false)}><PanelLeftOpen size={16} /></Button>}
      {children}
    </div>
  </div>
}
