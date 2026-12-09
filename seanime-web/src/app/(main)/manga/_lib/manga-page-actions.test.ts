import { describe, expect, it } from "vitest"
import { getMangaPageExtension, getMangaPageFilename } from "./manga-page-actions"

describe("manga page actions", () => {
    it("maps image types to extensions", () => {
        expect(getMangaPageExtension("image/jpeg")).toBe("jpg")
        expect(getMangaPageExtension("image/webp")).toBe("webp")
        expect(getMangaPageExtension("image/png")).toBe("png")
        expect(getMangaPageExtension(undefined)).toBe("png")
    })

    it("builds a safe filename", () => {
        expect(getMangaPageFilename("Frieren: Beyond / Journey", "12.5", 0, "image/jpeg")).toBe("Frieren_Beyond_Journey_ch12.5_p001.jpg")
        expect(getMangaPageFilename(undefined, undefined, 9)).toBe("manga_p010.png")
    })
})
