import { describe, expect, it } from "vitest"
import { lanczosResize } from "./lanczos"

function makePixels(width: number, height: number, fill: (x: number, y: number) => [number, number, number, number]) {
    const pixels = new Uint8ClampedArray(width * height * 4)
    for (let y = 0; y < height; y++) {
        for (let x = 0; x < width; x++) {
            const [r, g, b, a] = fill(x, y)
            const o = (y * width + x) * 4
            pixels[o] = r
            pixels[o + 1] = g
            pixels[o + 2] = b
            pixels[o + 3] = a
        }
    }
    return pixels
}

function pixelAt(pixels: Uint8ClampedArray, width: number, x: number, y: number) {
    const o = (y * width + x) * 4
    return [pixels[o], pixels[o + 1], pixels[o + 2], pixels[o + 3]]
}

describe("lanczosResize", () => {
    it("returns the requested dimensions", () => {
        const source = makePixels(16, 8, () => [10, 20, 30, 255])
        const out = lanczosResize(source, 16, 8, 5, 3)
        expect(out.length).toBe(5 * 3 * 4)
    })

    it("keeps left/right order when downscaling", () => {
        // Left half pure red, right half pure blue.
        const source = makePixels(20, 10, x => (x < 10 ? [255, 0, 0, 255] : [0, 0, 255, 255]))
        const out = lanczosResize(source, 20, 10, 10, 5)

        const left = pixelAt(out, 10, 0, 2)
        const right = pixelAt(out, 10, 9, 2)

        // Channel order is [r, g, b, a].
        expect(left[0]).toBeGreaterThan(left[2])
        expect(right[2]).toBeGreaterThan(right[0])
    })

    it("stitches stripe results into the same output as a full run", () => {
        const source = makePixels(12, 6, (x, y) => [x * 20, y * 40, 128, 255])

        const full = lanczosResize(source, 12, 6, 6, 4)

        const top = lanczosResize(source, 12, 6, 6, 4, 0, 2)
        const bottom = lanczosResize(source, 12, 6, 6, 4, 2, 4)
        const stitched = new Uint8ClampedArray(6 * 4 * 4)
        stitched.set(top, 0)
        stitched.set(bottom, 2 * 6 * 4)

        expect(Array.from(stitched)).toEqual(Array.from(full))
    })

    it("preserves alpha for transparent pixels", () => {
        const source = makePixels(8, 8, () => [255, 255, 255, 0])
        const out = lanczosResize(source, 8, 8, 4, 4)
        for (let i = 3; i < out.length; i += 4) {
            expect(out[i]).toBe(0)
        }
    })

    it("keeps opaque pixels opaque", () => {
        const source = makePixels(10, 10, () => [123, 45, 67, 255])
        const out = lanczosResize(source, 10, 10, 4, 4)
        for (let i = 3; i < out.length; i += 4) {
            expect(out[i]).toBe(255)
        }
    })
})
