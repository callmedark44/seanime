export function getMangaPageExtension(mimeType: string | undefined): string {
    switch (mimeType) {
        case "image/jpeg":
            return "jpg"
        case "image/webp":
            return "webp"
        case "image/gif":
            return "gif"
        case "image/avif":
            return "avif"
        default:
            return "png"
    }
}

export function getMangaPageFilename(title: string | undefined, chapterNumber: string | number | undefined, pageIndex: number, mimeType?: string): string {
    const safeTitle = (title || "manga").replace(/[\\/:*?"<>|]+/g, "_").trim().replace(/[\s_]+/g, "_").replace(/^_+|_+$/g, "") || "manga"
    const chapter = chapterNumber === undefined || chapterNumber === "" ? "" : `_ch${String(chapterNumber).replace(/[^a-zA-Z0-9.-]+/g, "_")}`
    return `${safeTitle}${chapter}_p${String(pageIndex + 1).padStart(3, "0")}.${getMangaPageExtension(mimeType)}`
}

async function fetchPageBlob(url: string): Promise<Blob> {
    const response = await fetch(url, { credentials: "include" })
    if (!response.ok) throw new Error(`Failed to fetch page (${response.status})`)
    return response.blob()
}

async function convertToPng(blob: Blob): Promise<Blob> {
    if (blob.type === "image/png") return blob
    const bitmap = await createImageBitmap(blob)
    const canvas = document.createElement("canvas")
    canvas.width = bitmap.width
    canvas.height = bitmap.height
    const context = canvas.getContext("2d")
    if (!context) throw new Error("Canvas is not supported")
    context.drawImage(bitmap, 0, 0)
    return await new Promise<Blob>((resolve, reject) => {
        canvas.toBlob(result => result ? resolve(result) : reject(new Error("Failed to convert page to PNG")), "image/png")
    })
}

export async function copyMangaPage(url: string): Promise<void> {
    if (!navigator.clipboard?.write || typeof ClipboardItem === "undefined") {
        throw new Error("Copying images is not supported in this browser")
    }
    const png = await convertToPng(await fetchPageBlob(url))
    await navigator.clipboard.write([new ClipboardItem({ "image/png": png })])
}

export async function saveMangaPage(url: string, filename: string): Promise<void> {
    const blob = await fetchPageBlob(url)
    const actualFilename = filename.replace(/\.[^.]+$/, `.${getMangaPageExtension(blob.type)}`)
    const objectUrl = URL.createObjectURL(blob)
    try {
        const anchor = document.createElement("a")
        anchor.href = objectUrl
        anchor.download = actualFilename
        document.body.appendChild(anchor)
        anchor.click()
        anchor.remove()
    } finally {
        URL.revokeObjectURL(objectUrl)
    }
}
