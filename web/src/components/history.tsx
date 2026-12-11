// Back and forward in the top bar: the browser's own history, with each entry
// stamped with its position so the arrows know when there is somewhere to go.
// Survives reloads (history.state and sessionStorage both do).
import { useEffect, useState } from "react"
import { ArrowLeft, ArrowRight } from "lucide-react"
import { useStrings } from "../strings"
import { Button } from "./ui"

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
  return <span className="back-forward" role="group" aria-label={phrasing("History", "前进后退")}>
    <Button className="icon-button" aria-label={phrasing("Back", "后退")} title={phrasing("Back", "后退")} aria-keyshortcuts="Alt+ArrowLeft" disabled={index <= 0} onClick={() => history.back()}><ArrowLeft size={16} /></Button>
    <Button className="icon-button" aria-label={phrasing("Forward", "前进")} title={phrasing("Forward", "前进")} aria-keyshortcuts="Alt+ArrowRight" disabled={index >= max} onClick={() => history.forward()}><ArrowRight size={16} /></Button>
  </span>
}
