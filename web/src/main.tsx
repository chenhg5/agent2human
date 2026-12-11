import { useEffect, useMemo, useState } from "react"
import { createRoot } from "react-dom/client"
import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { stringsFor, StringsContext } from "./strings"
import { useLanguage } from "./components/language"
import { ProtoApp } from "./proto/app"
import { setFavicon } from "./brand/logo"
import "./style.css"

type Theme = "system" | "light" | "dark"

function useTheme() {
  const [theme, setTheme] = useState<Theme>(() => {
    const saved = localStorage.getItem("a2h-ui-theme")
    return saved === "dark" || saved === "light" ? saved : "system"
  })
  useEffect(() => {
    const preference = matchMedia("(prefers-color-scheme: dark)")
    const update = () => {
      document.documentElement.dataset.theme = theme === "system" ? (preference.matches ? "dark" : "light") : theme
    }
    update()
    localStorage.setItem("a2h-ui-theme", theme)
    preference.addEventListener("change", update)
    return () => preference.removeEventListener("change", update)
  }, [theme])
  return [theme, setTheme] as const
}

function LocalizedApp() {
  const { language, locale, changeLanguage } = useLanguage()
  const strings = useMemo(() => stringsFor(locale), [locale])
  const [theme, setTheme] = useTheme()
  useEffect(() => { document.documentElement.lang = strings.chinese ? "zh-CN" : "en" }, [strings.chinese])
  return <StringsContext.Provider value={strings}>
    <ProtoApp language={language} changeLanguage={changeLanguage} theme={theme} setTheme={setTheme} />
  </StringsContext.Provider>
}

const client = new QueryClient({ defaultOptions: { queries: { staleTime: 1000, retry: false, refetchOnWindowFocus: true } } })
document.documentElement.dataset.theme = matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light"
setFavicon()
createRoot(document.getElementById("root")!).render(
  <QueryClientProvider client={client}>
    <LocalizedApp />
  </QueryClientProvider>,
)
