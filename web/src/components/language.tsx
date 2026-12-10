import { useEffect, useState } from "react"
import * as Select from "@radix-ui/react-select"
import { Check, ChevronDown, Globe } from "lucide-react"
import { useStrings } from "../strings"
import { Button } from "./ui"

export type Language = "system" | "zh" | "en"
const storageKey = "a2h.lang"

function savedLanguage(): Language {
  const saved = localStorage.getItem(storageKey)
  return saved === "zh" || saved === "en" ? saved : "system"
}

export function useLanguage() {
  const [language, setLanguage] = useState(savedLanguage)
  const [systemLocale, setSystemLocale] = useState(() => navigator.language)
  useEffect(() => {
    const update = () => setSystemLocale(navigator.language)
    addEventListener("languagechange", update)
    return () => removeEventListener("languagechange", update)
  }, [])
  const supportedLocale = /^(zh|en)\b/i.test(systemLocale) ? systemLocale : "en"
  const locale = language === "system" ? supportedLocale : language === "zh" ? "zh-CN" : "en"
  const changeLanguage = (next: Language) => {
    localStorage.setItem(storageKey, next)
    setLanguage(next)
  }
  return { language, locale, changeLanguage }
}

export function LanguageMenu({ value, open, onOpenChange, onChange }: {
  value: Language; open: boolean; onOpenChange: (open: boolean) => void; onChange: (language: Language) => void
}) {
  const { chinese, t } = useStrings()
  const choices = [
    { id: "system", label: t("system") },
    { id: "zh", label: "中文", lang: "zh-CN" },
    { id: "en", label: "English", lang: "en" },
  ] as const
  return <Select.Root value={value} open={open} onOpenChange={onOpenChange} onValueChange={(next) => onChange(next as Language)}>
    <Select.Trigger asChild>
      <Button className="language-trigger" aria-label={t("interfaceLanguage")} title={t("interfaceLanguage")}>
        <Globe size={16} aria-hidden="true" />
        <Select.Value><span className="language-label" lang={chinese ? "zh-CN" : "en"}>{chinese ? "中文" : "English"}</span></Select.Value>
        <Select.Icon asChild><ChevronDown size={12} /></Select.Icon>
      </Button>
    </Select.Trigger>
    <Select.Portal>
      <Select.Content position="popper" side="top" sideOffset={6} align="end" collisionPadding={8}
        className="picker select-menu language-menu" aria-label={t("interfaceLanguage")} aria-describedby="language-note">
        <Select.Viewport className="select-options">
          {choices.map((choice) => <Select.Item className="select-option" key={choice.id} value={choice.id}>
            <Select.ItemText>{choice.id === "system" ? choice.label : <span lang={choice.lang}>{choice.label}</span>}</Select.ItemText>
            <Select.ItemIndicator><Check size={14} /></Select.ItemIndicator>
          </Select.Item>)}
        </Select.Viewport>
        <p className="language-note" id="language-note">{t("languageNote")}</p>
      </Select.Content>
    </Select.Portal>
  </Select.Root>
}
