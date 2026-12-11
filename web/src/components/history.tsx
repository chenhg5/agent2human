// Back and forward in the top bar: the browser's own history, with each entry
// stamped with its position so the arrows know when there is somewhere to go.
// Survives reloads (history.state and sessionStorage both do).
import { useEffect, useState } from "react"
import { ChevronLeft, ChevronRight } from "lucide-react"
import { useStrings } from "../strings"

const KEY = "a2h-history-max"
const indexOf = () => (history.state as { a2hIndex?: number } | null)?.a2hIndex
const readMax = () => { try { return Number(sessionStorage.getItem(KEY) ?? 0) } catch { return 0 } }
const writeMax = (n: number) => { try { sessionStorage.setItem(KEY, String(n)) } catch { /* private mode */ } }

function useHistoryPosition() {
  const [pos, setPos] = useState(() => {
    let index = indexOf()
    if (index === undefined) { index = 0; history.replaceState({ ...(history.state ?? {}), a2hIndex: 0 }, ""); writeMax(0) }
    return { index, max: Math.max(readMax(), index) }
  })
  useEffect(() => {
    const onHash = () => {
      const known = indexOf()
      if (known !== undefined) { setPos({ index: known, max: readMax() }); return } // back or forward
      setPos((before) => { // a new entry: whatever was ahead of it is gone
        const index = before.index + 1
        history.replaceState({ ...(history.state ?? {}), a2hIndex: index }, "")
        writeMax(index)
        return { index, max: index }
      })
    }
    addEventListener("hashchange", onHash)
    return () => removeEventListener("hashchange", onHash)
  }, [])
  return pos
}

export function BackForward() {
  const { phrasing } = useStrings()
  const { index, max } = useHistoryPosition()
  const mod = /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘" : "Ctrl+"
  useEffect(() => { // ⌘[ and ⌘] (Ctrl on other systems), as in myco
    const onKey = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return
      if (e.key === "[") { e.preventDefault(); history.back() } else if (e.key === "]") { e.preventDefault(); history.forward() }
    }
    addEventListener("keydown", onKey)
    return () => removeEventListener("keydown", onKey)
  }, [])
  return <span className="nav-arrows" role="group" aria-label={phrasing("History", "前进后退")}>
    <button type="button" className="plain-icon" aria-label={phrasing("Back", "后退")} title={phrasing(`Back (${mod}[)`, `后退（${mod}[）`)} aria-keyshortcuts="Meta+BracketLeft Control+BracketLeft" disabled={index <= 0} onClick={() => history.back()}><ChevronLeft size={16} /></button>
    <button type="button" className="plain-icon" aria-label={phrasing("Forward", "前进")} title={phrasing(`Forward (${mod}])`, `前进（${mod}]）`)} aria-keyshortcuts="Meta+BracketRight Control+BracketRight" disabled={index >= max} onClick={() => history.forward()}><ChevronRight size={16} /></button>
  </span>
}
