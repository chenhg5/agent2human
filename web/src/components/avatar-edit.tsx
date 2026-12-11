// Changing a contact's photo: click the photo, drop an image on the header, or
// paste one. Any picture opens a crop dialog (drag to move, zoom, round
// preview); the result is a 256 px square, compressed below the server's
// 256 KB limit, so the size of the original never matters.
import { useEffect, useRef, useState, type DragEvent, type KeyboardEvent, type PointerEvent } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { Camera, Minus, Plus, Trash2 } from "lucide-react"
import { type Contact } from "../api"
import { useStrings } from "../strings"
import { Avatar, avatarURL, bumpAvatar, Button } from "./ui"
import { ErrorNotice } from "./common"
import { Modal } from "../pages/manage"

const VIEW = 240, OUT = 256, LIMIT = 250_000, MAX_ZOOM = 4

const firstImage = (files?: FileList | null) => Array.from(files ?? []).find((f) => f.type.startsWith("image/"))

async function upload(id: string, body?: Blob) {
  const path = `/api/contacts/${encodeURIComponent(id)}/avatar`
  const response = await fetch(path, body ? { method: "PUT", body, credentials: "same-origin", headers: { "Content-Type": body.type || "application/octet-stream" } }
    : { method: "DELETE", credentials: "same-origin" })
  const result = await response.json()
  if (!response.ok) throw Object.assign(new Error(result.message), { code: result.error, suggestion: result.suggestion })
}

/** The photo control for the person header while editing: everything about choosing, cropping and saving a photo. */
export function useAvatarEdit(contact: Contact) {
  const queryClient = useQueryClient()
  const input = useRef<HTMLInputElement>(null)
  const [file, setFile] = useState<File>()
  const [busy, setBusy] = useState(false)
  const [dragging, setDragging] = useState(false)
  const [error, setError] = useState<unknown>()
  const run = async (body?: Blob) => {
    setBusy(true); setError(undefined)
    try { await upload(contact.id, body); bumpAvatar(contact.id); await queryClient.invalidateQueries({ queryKey: ["contacts"] }); setFile(undefined) }
    catch (e) { setError(e) } finally { setBusy(false) }
  }
  const choose = (f?: File) => { setError(undefined); if (f) setFile(f) }
  // Pasting an image anywhere on the page while editing picks it.
  useEffect(() => {
    const onPaste = (e: ClipboardEvent) => { const f = firstImage(e.clipboardData?.files); if (f) { e.preventDefault(); choose(f) } }
    document.addEventListener("paste", onPaste)
    return () => document.removeEventListener("paste", onPaste)
  }, [])
  const drop = {
    onDragOver: (e: DragEvent) => { if (Array.from(e.dataTransfer.items).some((i) => i.kind === "file")) { e.preventDefault(); setDragging(true) } },
    onDragLeave: (e: DragEvent) => { if (!e.currentTarget.contains(e.relatedTarget as Node)) setDragging(false) },
    onDrop: (e: DragEvent) => { e.preventDefault(); setDragging(false); choose(firstImage(e.dataTransfer.files)) },
  }
  return { input, file, busy, dragging, error, drop, choose, open: () => input.current?.click(), remove: () => void run(), save: (b: Blob) => run(b), cancel: () => setFile(undefined) }
}

type Edit = ReturnType<typeof useAvatarEdit>

/** The photo itself as a button, with a camera badge; opens the file picker. */
export function AvatarButton({ contact, edit }: { contact: Contact; edit: Edit }) {
  const { phrasing } = useStrings()
  return <>
    <button type="button" className={`avatar-button ${edit.dragging ? "dragging" : ""}`} disabled={edit.busy} onClick={edit.open}
      aria-label={contact.has_avatar ? phrasing("Change photo", "换头像") : phrasing("Add photo", "上传头像")}>
      <Avatar name={contact.name} large src={avatarURL(contact.id, contact.has_avatar)} />
      <span className="avatar-button-overlay" aria-hidden="true"><Camera size={18} /></span>
      <span className="avatar-button-badge" aria-hidden="true"><Camera size={11} /></span>
    </button>
    <input ref={edit.input} type="file" accept="image/*" hidden aria-label={phrasing("Choose a photo", "选择头像")}
      onChange={(e) => { edit.choose(firstImage(e.target.files)); e.target.value = "" }} />
    {edit.file && <AvatarCropper file={edit.file} name={contact.name} busy={edit.busy} error={edit.error} onCancel={edit.cancel} onSave={(b) => void edit.save(b)} />}
  </>
}

/** The line under the name while editing: how to change the photo, and Remove. */
export function AvatarHint({ contact, edit }: { contact: Contact; edit: Edit }) {
  const { phrasing } = useStrings()
  return <div className="avatar-hint">
    <span className="muted">{edit.dragging ? phrasing("Drop the picture to use it", "松手就用这张图")
      : phrasing("Click the photo, or drop or paste a picture here; you crop it next. Kept on this computer.", "点头像选图，也可以把图片拖到这里或直接粘贴；接着裁剪，只存在本机。")}</span>
    {contact.has_avatar && <Button className="subtle" disabled={edit.busy} onClick={edit.remove}><Trash2 size={13} />{phrasing("Remove photo", "移除头像")}</Button>}
    {edit.error != null && !edit.file && <ErrorNotice error={edit.error} />}
  </div>
}

function AvatarCropper({ file, name, busy, error, onCancel, onSave }: { file: File; name: string; busy: boolean; error: unknown; onCancel: () => void; onSave: (b: Blob) => void }) {
  const { phrasing } = useStrings()
  const [img, setImg] = useState<HTMLImageElement>()
  const [broken, setBroken] = useState(false)
  const [zoom, setZoom] = useState(1)
  const [pos, setPos] = useState({ x: 0, y: 0 })
  const drag = useRef<{ px: number; py: number; x: number; y: number } | undefined>(undefined)
  // A data: address, since the page's content policy allows data: images but not blob: ones.
  const [url, setUrl] = useState("")
  useEffect(() => {
    const reader = new FileReader()
    reader.onload = () => setUrl(String(reader.result))
    reader.onerror = () => setBroken(true)
    reader.readAsDataURL(file)
    return () => reader.abort()
  }, [file])
  useEffect(() => {
    if (!url) return
    const i = new Image()
    i.onload = () => { setImg(i); const s = VIEW / Math.min(i.naturalWidth, i.naturalHeight); setPos({ x: (VIEW - i.naturalWidth * s) / 2, y: (VIEW - i.naturalHeight * s) / 2 }) }
    i.onerror = () => setBroken(true)
    i.src = url
  }, [url])
  const base = img ? VIEW / Math.min(img.naturalWidth, img.naturalHeight) : 1
  const scale = base * zoom
  const clamp = (p: { x: number; y: number }, s = scale) => !img ? p : {
    x: Math.min(0, Math.max(VIEW - img.naturalWidth * s, p.x)), y: Math.min(0, Math.max(VIEW - img.naturalHeight * s, p.y)),
  }
  const zoomTo = (z: number) => {
    const next = Math.min(MAX_ZOOM, Math.max(1, z))
    // keep the centre of the frame where it is
    const k = next / zoom, c = VIEW / 2
    setPos(clamp({ x: c - (c - pos.x) * k, y: c - (c - pos.y) * k }, base * next))
    setZoom(next)
  }
  const onPointerDown = (e: PointerEvent) => { e.currentTarget.setPointerCapture(e.pointerId); drag.current = { px: e.clientX, py: e.clientY, ...pos } }
  const onPointerMove = (e: PointerEvent) => { const d = drag.current; if (d) setPos(clamp({ x: d.x + e.clientX - d.px, y: d.y + e.clientY - d.py })) }
  const onKeyDown = (e: KeyboardEvent) => {
    const step = e.shiftKey ? 20 : 5
    const moves: Record<string, [number, number]> = { ArrowLeft: [step, 0], ArrowRight: [-step, 0], ArrowUp: [0, step], ArrowDown: [0, -step] }
    if (moves[e.key]) { e.preventDefault(); setPos(clamp({ x: pos.x + moves[e.key][0], y: pos.y + moves[e.key][1] })) }
    if (e.key === "+" || e.key === "=") { e.preventDefault(); zoomTo(zoom + 0.2) }
    if (e.key === "-") { e.preventDefault(); zoomTo(zoom - 0.2) }
  }
  const save = async () => {
    if (!img) return
    const canvas = document.createElement("canvas")
    canvas.width = canvas.height = OUT
    const ctx = canvas.getContext("2d")!
    ctx.imageSmoothingQuality = "high"
    ctx.drawImage(img, -pos.x / scale, -pos.y / scale, VIEW / scale, VIEW / scale, 0, 0, OUT, OUT)
    const encode = (type: string, q: number) => new Promise<Blob | null>((r) => canvas.toBlob(r, type, q))
    let blob = await encode("image/webp", 0.9)
    if (!blob || blob.type !== "image/webp") blob = await encode("image/jpeg", 0.9)
    for (let q = 0.8; blob && blob.size > LIMIT && q > 0.3; q -= 0.15) blob = await encode("image/jpeg", q)
    if (blob) onSave(blob)
  }
  return <Modal open className="avatar-crop-dialog" onOpenChange={(o) => !o && onCancel()} title={phrasing(`Photo for ${name}`, `${name}的头像`)} footer={<>
    <Button onClick={onCancel} disabled={busy}>{phrasing("Cancel", "取消")}</Button>
    <Button className="primary" disabled={busy || !img} onClick={() => void save()}>{busy ? phrasing("Saving…", "正在保存…") : phrasing("Use this photo", "用这张")}</Button></>}>
    {broken ? <p className="notice" role="alert">{phrasing("This picture can't be opened here. Try a PNG, JPEG or WebP.", "这张图打不开，换一张 PNG、JPEG 或 WebP 试试。")}</p> : <div className="crop-body">
      <div className="crop-view" style={{ width: VIEW, height: VIEW }} tabIndex={0} role="img"
        aria-label={phrasing("Crop area: drag or use the arrow keys to move, + and − to zoom", "裁剪区域：拖动或用方向键移动，+ 和 − 缩放")}
        onPointerDown={onPointerDown} onPointerMove={onPointerMove} onPointerUp={() => { drag.current = undefined }} onKeyDown={onKeyDown}
        onWheel={(e) => zoomTo(zoom - e.deltaY / 400)}>
        {img && <img src={url} alt="" draggable={false} style={{ width: img.naturalWidth, height: img.naturalHeight, transform: `translate(${pos.x}px, ${pos.y}px) scale(${scale})` }} />}
        <span className="crop-mask" aria-hidden="true" />
      </div>
      <div className="crop-side">
        <span className="crop-preview-label muted">{phrasing("Preview", "预览")}</span>
        <div className="crop-previews" aria-hidden="true">
          {[56, 23].map((size) => <span key={size} className="crop-preview" style={{ width: size, height: size }}>
            {img && <img src={url} alt="" style={{ width: img.naturalWidth, height: img.naturalHeight, transform: `translate(${pos.x * size / VIEW}px, ${pos.y * size / VIEW}px) scale(${scale * size / VIEW})` }} />}
          </span>)}
        </div>
      </div>
      <div className="crop-zoom">
        <Button className="icon-button" aria-label={phrasing("Zoom out", "缩小")} disabled={zoom <= 1} onClick={() => zoomTo(zoom - 0.25)}><Minus size={14} /></Button>
        <input type="range" min={1} max={MAX_ZOOM} step={0.01} value={zoom} aria-label={phrasing("Zoom", "缩放")} onChange={(e) => zoomTo(Number(e.target.value))} />
        <Button className="icon-button" aria-label={phrasing("Zoom in", "放大")} disabled={zoom >= MAX_ZOOM} onClick={() => zoomTo(zoom + 0.25)}><Plus size={14} /></Button>
      </div>
      <p className="muted crop-note">{phrasing("Saved as a 256 px square; the original is not kept.", "会存成 256 像素的方图，原图不保留。")}</p>
    </div>}
    {error != null && <ErrorNotice error={error} />}
  </Modal>
}

/** The header while editing: the photo is a button, and a picture can be dropped or pasted onto it. */
export function EditingHeader({ contact }: { contact: Contact }) {
  const edit = useAvatarEdit(contact)
  return <header className={`contact-header editing ${edit.dragging ? "dragging" : ""}`} {...edit.drop}>
    <AvatarButton contact={contact} edit={edit} />
    <div><h2>{contact.name}</h2><AvatarHint contact={contact} edit={edit} /></div>
  </header>
}
