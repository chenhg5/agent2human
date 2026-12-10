import type { Clearance, LimitedBy, Sensitivity, Withheld } from "../api"
import { useStrings } from "../strings"
import { labelSource, nameOf, type Catalog } from "./common"
import { Panel } from "./ui"

export function ClearancePanel({ level, from, limitedBy, withheld, categories = [], data, mark }: {
  level: Clearance; from?: string; limitedBy?: LimitedBy; withheld?: Withheld[]; categories?: Sensitivity[]; data: Catalog; mark?: React.ReactNode
}) {
  const strings = useStrings()
  const { t, phrasing } = strings
  const source = from === "default" ? t("defaultClearance")
    : from?.startsWith("contact:") ? t("personalSetting")
    : from?.startsWith("group:") ? t("groupSetting")
    : from?.startsWith("role:") ? phrasing(`From role: ${nameOf(data.roles, from.slice(5))}`, `来自角色：${nameOf(data.roles, from.slice(5))}`)
    : from ? labelSource(from, data, strings) : ""
  const limit = limitedBy && (limitedBy.via
    ? phrasing(`${limitedBy.name} has the lowest clearance in ${nameOf(data.groups, limitedBy.via)}.`, `「${nameOf(data.groups, limitedBy.via)}」里知悉级别最低的是 ${limitedBy.name}。`)
    : withheld && phrasing(`Limited by ${limitedBy.name}.`, `由 ${limitedBy.name} 的知悉级别决定。`))
  return <Panel title={t(withheld ? "informationBoundary" : "clearance")} className={withheld ? "information-boundary" : undefined}>
    <div className="plain-row">
      <span className="chip">{t(level)}</span>{mark && <> {mark}</>}
      {source && <span className="muted ml-2" title={from}>{source}</span>}
      {limit && <p className="mt-2">{limit}</p>}
    </div>
    {withheld && <div className="plain-row">
      <h4 className="boundary-label">{t("withheld")}</h4>
      {withheld.length ? <ul>{withheld.map((item) => {
        const category = categories.find(({ id }) => id === item.id)
        if (!category) return <li className="boundary-category" key={item.id}>
          <CategoryHeading item={item} />
        </li>
        const tooltip = [category.description, category.terms.length ? `${t("keywords")}: ${category.terms.join(" · ")}` : ""].filter(Boolean).join("\n")
        return <li key={item.id}><details className="boundary-category">
          <summary title={tooltip}><CategoryHeading item={item} /></summary>
          <CategoryDetails category={category} />
        </details></li>
      })}</ul> : <p className="muted">{t("noWithheld")}</p>}
    </div>}
  </Panel>
}

function CategoryHeading({ item }: { item: Withheld }) {
  const { t } = useStrings()
  return <><span>{item.name}</span> <span className="chip">{t(item.level)}</span></>
}

function CategoryDetails({ category }: { category: Sensitivity }) {
  const { t } = useStrings()
  return <>
    {category.description && <p>{category.description}</p>}
    <div className="category-keywords"><span className="muted">{t("keywords")}</span>
      <ul className="directory-tags">{category.terms.map((term, index) => <li className="chip" key={index}>{term}</li>)}</ul>
    </div>
  </>
}

export function SensitivityView({ categories }: { categories: Sensitivity[] }) {
  const { t } = useStrings()
  return <div className="brief-view sensitivity-list">
    {categories.length ? categories.map((category) => <Panel key={category.id} title={<CategoryHeading item={category} />}>
      <div className="plain-row"><CategoryDetails category={category} /></div>
    </Panel>) : <p className="muted">{t("noData")}</p>}
  </div>
}
