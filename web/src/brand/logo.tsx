// The a2h "ah" ribbon mark, from glenn's SVG (brand/logo-original.svg).
// Only the colour changes: the paths fill with currentColor, set by --brand.
const paths = [
  "M 534.055 87.771 C 534.055 39.297 573.351 0 621.826 0 C 670.301 0 709.598 39.297 709.598 87.771 L 709.598 185.998 C 772.678 146.035 852.51 143.573 917.933 179.573 C 983.356 215.573 1024 284.328 1024 359.002 L 1024 614.4 L 892.343 614.4 L 892.343 388.259 C 892.343 359.575 880.312 332.205 859.177 312.811 C 838.042 293.417 809.741 283.777 781.162 286.236 C 752.583 288.696 726.346 303.03 708.836 325.75 C 691.326 348.47 684.148 377.492 689.049 405.755 C 632.635 372.529 580.571 332.419 534.055 286.347 L 534.055 87.771 Z",
  "M 687.543 438.655 L 687.543 593.725 C 560.969 533.045 449.758 444.525 362.231 334.79 C 330.696 295.254 277.334 280.447 229.936 298.08 C 190.124 312.89 166.632 354.085 174.156 395.89 C 181.68 437.696 218.062 468.114 260.539 468.114 L 387.769 468.114 L 387.769 409.141 C 427.958 452.239 472.03 491.545 519.426 526.561 L 519.426 614.4 L 204.8 614.4 C 141.13 614.4 81.081 584.787 42.321 534.274 C 3.561 483.761 -9.501 418.095 6.978 356.594 C 35.466 250.277 124.998 171.458 234.068 156.676 C 343.137 141.894 450.419 194.04 506.177 288.939 C 517.097 307.524 530.883 324.27 547.025 338.556 C 590.21 376.775 637.311 410.328 687.543 438.655 Z",
]

export function Logo({ className = "", title }: { className?: string; title?: string }) {
  return <svg className={className} viewBox="0 0 1024 614.4" role={title ? "img" : undefined} aria-hidden={title ? undefined : true} aria-label={title}>
    {paths.map((d) => <path key={d.slice(0, 12)} d={d} fill="currentColor" fillRule="evenodd" />)}
  </svg>
}

export type Brand = "a" | "b" | "c"
// Favicon colours per scheme, light and dark tab strips.
const faviconColors: Record<Brand, [light: string, dark: string]> = {
  a: ["#f04a20", "#ff6b45"], b: ["#b5531a", "#ec8a55"], c: ["#1d1d1f", "#f2f2f4"],
}

/** A square SVG favicon: the mark centred, slightly bolder at small sizes by a thin outline in its own colour. */
export function faviconURL(brand: Brand) {
  const [light, dark] = faviconColors[brand]
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="-24 -229 1072 1072"><style>path{fill:${light};stroke:${light};stroke-width:28;stroke-linejoin:round}@media (prefers-color-scheme:dark){path{fill:${dark};stroke:${dark}}}</style>${paths.map((d) => `<path fill-rule="evenodd" d="${d}"/>`).join("")}</svg>`
  return `data:image/svg+xml,${encodeURIComponent(svg)}`
}

export function applyBrand(brand: Brand) {
  document.documentElement.dataset.brand = brand
  let link = document.querySelector<HTMLLinkElement>("link[rel=icon]")
  if (!link) {
    link = document.createElement("link")
    link.rel = "icon"
    document.head.append(link)
  }
  link.type = "image/svg+xml"
  link.href = faviconURL(brand)
}

export function readBrand(): Brand {
  const wanted = new URLSearchParams(location.search).get("brand") ?? localStorage.getItem("a2h-brand")
  return wanted === "b" || wanted === "c" ? wanted : "a"
}
