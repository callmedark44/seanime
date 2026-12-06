export function getTitleSearchVariants(title: string | null): (string | undefined)[] {
    if (!title) return [undefined]
    const variants = [title]
    const commaIndex = title.indexOf(",")
    if (commaIndex > 0) {
        variants.push(title.slice(0, commaIndex).trim())
    }
    const words = title.split(/\s+/).filter(Boolean)
    if (words.length > 3) {
        variants.push(words.slice(0, 3).join(" ").replace(/[.,:;!?]+$/, ""))
    }
    return [...new Set(variants)]
}
