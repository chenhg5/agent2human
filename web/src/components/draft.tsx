import { useCallback, useEffect, useRef, useState } from "react"
import { useMutation } from "@tanstack/react-query"
import { ArrowRight, Check as Tick, ChevronRight, CircleAlert, CircleCheck, CircleX, LockKeyhole, Plus, X } from "lucide-react"
import { m } from "motion/react"
import { api, type Brief, type Check, type Draft, type DraftPreview, type Report, type Selection, type Strength } from "../api"
import { useStrings } from "../strings"
import { type Catalog, ErrorNotice, nameOf, Source } from "./common"
import { Badge, Button, ContextSelect, Fold } from "./ui"

type Structured = { summary: string; points: string[]; question: string; options: string[]; deadline: string }
export const emptyStructured: Structured = { summary: "", points: [], question: "", options: [], deadline: "" }
export type EditorState = { mode: "form" | "text"; text: string; fields: Structured }
export const emptyEditor: EditorState = { mode: "form", text: "", fields: emptyStructured }

type Review = { key: string; dataset: string; result: Report }

export function useDraftReview(selection: Selection, input: EditorState) {
  const fields = input.fields
  const draft: Draft = input.mode === "text" ? { text: input.text } : {
    summary: fields.summary,
    points: fields.points.filter((point) => point.trim()),
    ...(fields.question.trim() ? {
      ask: { question: fields.question, options: fields.options.filter((option) => option.trim()), deadline: fields.deadline },
    } : {}),
  }
  const dataset = JSON.stringify(selection)
  const request = JSON.stringify({ ...selection, draft })
  const enabled = !!(selection.to.length && selection.scenario && (input.mode === "text" ? input.text.trim() : fields.summary.trim()))
  const abort = useRef<AbortController | null>(null)
  const timer = useRef<number | undefined>(undefined)
  const [history, setHistory] = useState<Review[]>([])
  const [running, setRunning] = useState(false)
  const [failure, setFailure] = useState<{ key: string; error: unknown } | null>(null)
  const { mutateAsync } = useMutation({
    gcTime: 0,
    mutationFn: ({ payload, signal }: { payload: string; signal: AbortSignal }) => api<Report>("draft/check", signal, JSON.parse(payload)),
  })
  const run = useCallback(async () => {
    if (!enabled) return
    window.clearTimeout(timer.current)
    abort.current?.abort()
    const controller = new AbortController()
    abort.current = controller
    setRunning(true)
    setFailure(null)
    try {
      const result = await mutateAsync({ payload: request, signal: controller.signal })
      if (!controller.signal.aborted) {
        setHistory((old) => [{ key: request, dataset, result }, ...old.filter((item) => item.key !== request && item.dataset === dataset)].slice(0, 2))
      }
    } catch (error) {
      if (!controller.signal.aborted) setFailure({ key: request, error })
    } finally {
      if (!controller.signal.aborted) setRunning(false)
    }
  }, [dataset, enabled, mutateAsync, request])
  useEffect(() => {
    timer.current = enabled ? window.setTimeout(run, 400) : undefined
    return () => {
      window.clearTimeout(timer.current)
      abort.current?.abort()
    }
  }, [enabled, run])
  const current = enabled ? history.find((entry) => entry.key === request)?.result : undefined
  const prior = enabled ? history.find((entry) => entry.dataset === dataset && entry.key !== request)?.result : undefined
  return { report: current, prior, running: enabled && (running || !current && !failure), failure: failure?.key === request ? failure.error : undefined, run, enabled }
}

const sectionLabels: Record<string, [string, string]> = {
  summary: ["Summary", "结论"], context: ["Context", "背景"], question: ["Question", "问题"], deadline: ["Deadline", "截止"],
  progress: ["Progress", "进展"], risks: ["Risks", "风险"], next_steps: ["Next steps", "下一步"], options: ["Options", "选项"],
  recommendation: ["Recommendation", "建议"], impact: ["Impact", "影响"], plan: ["Plan", "计划"], ask: ["Request", "请求"],
  reference: ["Reference", "关联事项"], reason: ["Reason", "原因"], alternative: ["Alternative", "替代方案"],
  acknowledge: ["Acknowledgment", "说明"], fix: ["Remedy", "补救"], prevention: ["Prevention", "预防"], specific_help: ["Help received", "具体帮助"],
}

function EditorFields({ editor, template, onChange, onTextMode }: {
  editor: EditorState; template: string[]; onChange: (value: EditorState) => void; onTextMode: () => void
}) {
  const { phrasing, t } = useStrings()
  const sectionName = (section: string) => sectionLabels[section] ? phrasing(...sectionLabels[section]) : section
  const { fields } = editor
  const save = (value: Partial<Structured>) => onChange({ ...editor, fields: { ...fields, ...value } })
  const textFields = template.filter((section) => !["ask", "question", "options", "deadline"].includes(section))
  const pointSlots = textFields.slice(1)
  const pointCount = Math.max(pointSlots.length, fields.points.length)
  const setPoint = (index: number, value: string) => {
    const points = Array.from({ length: Math.max(pointCount, index + 1) }, (_, i) => i === index ? value : fields.points[i] ?? "")
    save({ points })
  }
  return <section className="paper">
    <div className="paper-head">
      <div className="segments" role="group" aria-label={phrasing("Draft format", "草稿格式")}>
        <Button aria-pressed={editor.mode === "form"} onClick={() => onChange({ ...editor, mode: "form" })}>{t("form")}</Button>
        <Button aria-pressed={editor.mode === "text"} onClick={onTextMode}>{t("text")}</Button>
      </div>
      {editor.mode === "form" && template.length > 0 && <span className="template">{template.map(sectionName).join(" · ")}</span>}
    </div>
    {editor.mode === "text" ? <div className="text-editor">
      <label htmlFor="draft-text" className="sr-only">{t("text")}</label>
      <textarea id="draft-text" value={editor.text} onChange={(e) => onChange({ ...editor, text: e.target.value })} rows={8} />
    </div> : <div className="structured">
      <label htmlFor="summary">{textFields.length ? sectionName(textFields[0]) : t("summary")}</label>
      <textarea id="summary" rows={2} value={fields.summary} onChange={(e) => save({ summary: e.target.value })} />
      <span className="field-title">{t("points")}</span>
      <div className="repeat-field">
        {Array.from({ length: pointCount }, (_, i) => <div key={i} className="repeat-row">
          <input value={fields.points[i] ?? ""} aria-label={pointSlots[i] ? sectionName(pointSlots[i]) : `${t("points")} ${i + 1}`} placeholder={pointSlots[i] ? sectionName(pointSlots[i]) : undefined} onChange={(e) => setPoint(i, e.target.value)} />
          {i >= pointSlots.length && <Button aria-label={`${t("remove")} ${t("points")} ${i + 1}`} className="icon-button" onClick={() => save({ points: fields.points.filter((_, index) => index !== i) })}><X size={15} /></Button>}
        </div>)}
        <Button className="subtle" onClick={() => setPoint(pointCount, "")}><Plus size={14} />{t("addPoint")}</Button>
      </div>
      <label htmlFor="question">{t("ask")}</label>
      <input id="question" value={fields.question} onChange={(e) => save({ question: e.target.value })} />
      <span className="field-title">{t("options")}</span>
      <div className="repeat-field options-field">
        {fields.options.map((value, index) => <div className="repeat-row" key={index}>
          <div className="option-input">
            <span aria-hidden="true">{value}{"\u200b"}</span>
            <textarea rows={1} cols={1} value={value} aria-label={`${t("options")} ${index + 1}`}
              onChange={(e) => {
                const text = e.target.value.replace(/[\r\n]+/g, " ")
                save({ options: fields.options.map((v, i) => i === index ? text : v) })
              }} />
          </div>
          <Button className="icon-button" aria-label={`${t("remove")} ${t("options")} ${index + 1}`} onClick={() => save({ options: fields.options.filter((_, i) => i !== index) })}><X size={15} /></Button>
        </div>)}
        <Button className="subtle" onClick={() => save({ options: [...fields.options, ""] })}><Plus size={14} />{t("addOption")}</Button>
      </div>
      <label htmlFor="deadline">{t("deadline")}</label>
      <input id="deadline" placeholder={phrasing("For example, tomorrow by noon", "例如：明天中午前")} value={fields.deadline} onChange={(e) => save({ deadline: e.target.value })} />
    </div>}
  </section>
}

type Mark = { from: number; to: number; rule: string; strength: Strength }
function markLine(line: string, start: number, marks: Mark[], active?: string) {
  const chars = Array.from(line)
  const ends = new Set([0, chars.length])
  const hits = marks.filter((mark) => mark.to > start && mark.from < start + chars.length)
  for (const mark of hits) {
    ends.add(Math.max(0, mark.from - start))
    ends.add(Math.min(chars.length, mark.to - start))
  }
  const cuts = Array.from(ends).sort((a, b) => a - b)
  return cuts.slice(0, -1).map((cut, i) => {
    const end = cuts[i + 1]
    const text = chars.slice(cut, end).join("")
    const inside = hits.filter((hit) => cut + start >= hit.from && end + start <= hit.to)
    if (!inside.length) return text
    return <mark key={cut} className={`${inside.some((hit) => hit.strength === "must") ? "must" : ""} ${inside.some((hit) => hit.rule === active) ? "hot" : ""}`}>{text}</mark>
  })
}

function LayeredPreview({ preview, channel, marks, footerMarks, active, waiting }: {
  preview: DraftPreview; channel: string; marks: Mark[]; footerMarks: Mark[]; active?: string; waiting: boolean
}) {
  const { t, phrasing } = useStrings()
  const defaultChannel = channel === "lark" || channel === "slack" ? channel : "text"
  const [override, setOverride] = useState("")
  const selected = override || defaultChannel
  const hasCard = selected === "lark" && (selected === defaultChannel ? preview.capabilities.card : true)
  const collapsible = hasCard && (selected === defaultChannel ? preview.capabilities.collapsible : true)
  const details = preview.details_text && markLine(preview.details_text, Array.from(preview.visible_text).length + 2, marks, active)
  return <>
    <div className="section-heading format-preview-heading">{t("preview")}
      <ContextSelect label={t("previewChannel")} empty={t("system")} value={override} onChange={setOverride}
        choices={[{id: "lark", name: phrasing("Lark", "飞书")}, {id: "slack", name: "Slack"}, {id: "text", name: t("plainLayout")}]} />
    </div>
    <section className={`paper format-preview ${hasCard ? "lark-card" : selected === "slack" ? "slack-card" : ""}`}
      aria-label={t("preview")} aria-busy={waiting}>
      <div className="format-visible">{markLine(preview.visible_text, 0, marks, active)}</div>
      {details && (collapsible
        ? <details className="format-details"><summary>{t("showDetails")}</summary><div>{details}</div></details>
        : selected !== "slack" && <div className="format-details"><b>{t("details")}</b><div>{details}</div></div>)}
      {preview.footer && <div className="format-footer">{markLine(preview.footer, 0, footerMarks, active)}</div>}
      {details && selected === "slack" && <details className="format-details thread-preview">
        <summary>{t("threadReply")}</summary><div>{details}</div>
      </details>}
    </section>
  </>
}

function Preview({ report, brief, active, data, waiting, channel }: { report?: Report; brief?: Brief; active?: string; data: Catalog; waiting: boolean; channel: string }) {
  const { phrasing, t } = useStrings()
  const marks: Mark[] = (report?.checks ?? []).flatMap((check) => check.pass ? [] : (check.evidence ?? [])
    .filter((e) => !e.in || e.in === "text").map((e) => ({ from: e.start, to: e.end, rule: check.rule_id, strength: check.strength })))
  const text = report?.text ?? ""
  if (report?.preview) {
    const offset = Array.from(text).length + 2
    const footerMarks = report.checks.flatMap((check) => !check.pass ? (check.evidence ?? [])
      .filter((e) => e.in === "footer").map((e) => ({ from: e.start - offset, to: e.end - offset, rule: check.rule_id, strength: check.strength })) : [])
    return <LayeredPreview preview={report.preview} channel={channel} marks={marks} footerMarks={footerMarks} active={active} waiting={waiting} />
  }
  const lines = text.split("\n")
  const limitFor = (type: string) => {
    const matching = (brief?.checks ?? []).filter((check) => check.type === type && typeof check.params.value === "number")
    return matching.reduce<typeof matching[number] | undefined>((min, spec) => !min || spec.params.value! < min.params.value! ? spec : min, undefined)
  }
  const lineCheck = limitFor("max_lines")
  const lineLimit = lineCheck?.params.value
  const charLimit = limitFor("max_chars")?.params.value
  const who = lineCheck?.from.startsWith("contact:") ? nameOf(data.contacts, lineCheck.from.slice(8)) : ""
  const chars = Array.from(text.replace(/[\r\n]/g, "")).length
  const questions = (text.match(/[?？]+(?: +[?？]+)*/g) ?? []).length
  const emoji = Array.from(new Intl.Segmenter(undefined, { granularity: "grapheme" }).segment(text))
    .filter(({ segment }) => /\p{Extended_Pictographic}|\p{Regional_Indicator}/u.test(segment)).length
  let number = 0
  let offset = 0
  return <>
    <div className="section-heading">{t("preview")}<span>{t("previewSub")}</span></div>
    <section className="paper" aria-label={t("preview")} aria-busy={waiting}>
      {text ? <div className="lines">{lines.map((line, i) => {
        const start = offset
        offset += Array.from(line).length + 1
        if (!line.trim()) return <div key={i} className="line blank" />
        const row = ++number
        const over = lineLimit !== undefined && row > lineLimit
        return <div key={i}>
          {lineLimit !== undefined && row === lineLimit + 1 && <div className="line-limit"><span>{who ? phrasing(`${who}: ${lineLimit}-line limit`, `${who}的上限是 ${lineLimit} 行`) : `${t("over")} · ${lineLimit}`}</span></div>}
          <div className={`line${over ? " over" : ""}`}><span className="line-number" aria-hidden="true">{row}</span><span>{markLine(line, start, marks, active)}</span></div>
        </div>
      })}</div> : <p className="preview-empty">{waiting ? t("checking") : t("previewEmpty")}</p>}
      <div className="metrics">
        <span><b className={lineLimit !== undefined && number > lineLimit ? "over-count" : ""}>{number}</b>{lineLimit !== undefined && ` / ${lineLimit}`} {t("lines")}</span>
        <span><b className={charLimit !== undefined && chars > charLimit ? "over-count" : ""}>{chars}</b>{charLimit !== undefined && ` / ${charLimit}`} {t("chars")}</span>
        <span><b>{questions}</b> {t("questions")}</span>
        <span>{t("emoji")} <b>{emoji}</b></span>
        <span className="ml-auto">{t("autosave")}</span>
      </div>
    </section>
  </>
}

function CheckTitle({ check, data, titles }: { check: Check; data: Catalog; titles: Map<string, string> }) {
  const { checkName } = useStrings()
  return <div className="check-heading"><Badge strength={check.strength} />
    <span title={check.rule_id}>{checkName(check.type)}</span><Source from={check.from} data={data} />
    {titles.has(check.rule_id) && <span className="sr-only">{titles.get(check.rule_id)}</span>}
  </div>
}

export function DraftWorkspace({ editor, onChange, brief, review, data, titles, channel }: {
  editor: EditorState; onChange: (value: EditorState) => void; brief?: Brief; review: ReturnType<typeof useDraftReview>; data: Catalog; titles: Map<string, string>; channel: string
}) {
  const { t } = useStrings()
  const [active, setActive] = useState<string>()
  const report = review.report
  const failed = report?.checks.filter((check) => !check.pass) ?? []
  const passed = report?.checks.filter((check) => check.pass) ?? []
  const gate = report?.gate ?? brief?.gate
  const status = report?.verdict ?? "ready"
  const icon = status === "pass" ? <CircleCheck /> : status === "blocked" ? <CircleX /> : <CircleAlert />
  const quiet = brief?.knobs["timing.quiet_hours"]?.value
  const switchToText = () => {
    if (editor.mode === "text") return
    // Use the server rendering when available. An unchecked structured draft
    // stays in its own mode, so switching cannot throw its fields away.
    onChange({ ...editor, mode: "text", text: editor.text || report?.text || "" })
  }
  return <div className="draft-split">
    <div className="editor">
      <EditorFields editor={editor} template={brief?.template ?? []} onChange={onChange} onTextMode={switchToText} />
      <Preview report={report} brief={brief} active={active} data={data} waiting={review.running} channel={channel} />
      {review.prior && report && <Fold title={t("history")} className="paper history">
        <div className="history-grid">
          <div><b>{t("previous")} · {t(review.prior.verdict)}</b><pre>{review.prior.text}</pre></div>
          <div><b>{t("latest")} · {t(report.verdict)}</b><pre>{report.text}</pre></div>
        </div>
      </Fold>}
    </div>
    <aside className="results" aria-label={t("check")}>
      <div role="status" aria-live="polite">
        <m.div className="verdict" key={status} initial={{ opacity: 0 }} animate={{ opacity: 1 }}>
          <div className={`verdict-icon ${status}`}>{icon}</div>
          <div><h2>{t(status)}</h2>
            {review.running ? <p>{t("checking")}</p> : status !== "ready" && <p>{t(`${status}Sub`)}</p>}
          </div>
        </m.div>
      </div>
      {!review.enabled && <ol className="check-steps">
        <li>{t("stepRecipient")}</li>
        <li>{t("stepScenario")}</li>
        <li>{t("stepDraft")}</li>
      </ol>}
      {review.failure != null && <ErrorNotice error={review.failure} />}
      {gate?.approval === "required" && <div className="gate"><LockKeyhole size={16} /><div>
        <strong>{t("approval")}</strong>
        {gate.reasons.map((reason) => <p key={reason.rule_id}>{reason.rule_id === "as_user_high_risk" && <span className="chip ghost-chip">{t("ghostwrittenMode")}</span>} {reason.text} · <Source from={reason.from} data={data} /></p>)}
        {quiet && <p>{t("quiet")} {quiet}</p>}
      </div></div>}
      {report && <>
        {failed.length > 0 && <div className="section-heading">{t("failed")}<span>{failed.length}</span></div>}
        {failed.map((check) => <m.article layout="position" className={`check-card ${check.strength === "hint" ? "hint" : ""}`} key={check.rule_id} tabIndex={0}
          onPointerEnter={() => setActive(check.rule_id)} onPointerLeave={() => setActive(undefined)}
          onFocus={() => setActive(check.rule_id)} onBlur={() => setActive(undefined)}>
          <CheckTitle check={check} data={data} titles={titles} />
          {check.evidence?.map((e, i) => <p className="evidence" key={i}>{e.section && <span className="chip">{t(e.section)}</span>} {e.note && <span>{e.note} </span>}{e.snippet && (check.type === "disclosure" ? <q><mark className="must">{e.snippet}</mark></q> : <q>{e.snippet}</q>)}</p>)}
          {check.suggestion && <div className="suggestion"><ArrowRight size={14} /><span>{check.suggestion}</span></div>}
        </m.article>)}
        <Fold title={<><Tick className="pass-icon" size={16} />{t("passed")} · {passed.length}</>}>
          {passed.map((check) => <div className="plain-row" key={check.rule_id}><CheckTitle check={check} data={data} titles={titles} /></div>)}
          {!passed.length && <p className="plain-row">{t("noData")}</p>}
        </Fold>
        <Fold title={<><ChevronRight size={16} />{t("pending")} · {report.judge?.length ?? 0}</>}>
          {(report.judge ?? []).map((rule) => <div className="plain-row" key={rule.rule_id}>{rule.text}<div className="muted">{t("unevaluated")} · <Source from={rule.from} data={data} /></div></div>)}
          {!report.judge?.length && <p className="plain-row">{t("noData")}</p>}
        </Fold>
      </>}
    </aside>
  </div>
}
