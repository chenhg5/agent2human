import type { Sensitivity } from "../api"
import { useStrings } from "../strings"
import { CategoryDetails, CategoryHeading } from "./clearance"
import { Panel } from "./ui"

export function SensitivityView({ categories }: { categories: Sensitivity[] }) {
  const { t } = useStrings()
  return <div className="brief-view sensitivity-list">
    {categories.length ? categories.map((category) => <Panel key={category.id} title={<CategoryHeading item={category} />}>
      <div className="plain-row"><CategoryDetails category={category} /></div>
    </Panel>) : <p className="muted">{t("noData")}</p>}
  </div>
}
