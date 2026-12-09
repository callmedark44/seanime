// Scale-aware Lanczos3 resampling, ported from the Rem-Dl image viewer.
// The source footprint widens as the image shrinks (anti-aliasing on
// minification); coefficients are normalized at image edges; alpha is
// premultiplied during filtering.
//
// The function is self-contained on purpose: its source is stringified into a
// Web Worker so the same code runs on every thread.
export function lanczosResize(
    pixels: Uint8ClampedArray,
    sw: number,
    sh: number,
    dw: number,
    dh: number,
    y0: number = 0,
    y1: number = dh,
): Uint8ClampedArray {
    function taps(sourceSize: number, targetSize: number) {
        const ratio = sourceSize / targetSize
        const scale = Math.max(1, ratio), radius = 3 * scale
        const rows: { first: number, weights: Float32Array }[] = new Array(targetSize)
        for (let x = 0; x < targetSize; x++) {
            const center = (x + 0.5) * ratio - 0.5
            const first = Math.max(0, Math.ceil(center - radius))
            const last = Math.min(sourceSize - 1, Math.floor(center + radius))
            const weights = new Float32Array(last - first + 1)
            let sum = 0
            for (let i = first; i <= last; i++) {
                const t = Math.abs((i - center) / scale)
                const p = Math.PI * t
                const weight = t < 1e-8 ? 1 : t < 3 ? (Math.sin(p) * Math.sin(p / 3)) / ((p * p) / 3) : 0
                weights[i - first] = weight
                sum += weight
            }
            for (let i = 0; i < weights.length; i++) weights[i] /= sum
            rows[x] = { first, weights }
        }
        return rows
    }

    const horizontal = new Map<number, Float32Array>()
    const freeRows: Float32Array[] = []
    const xTaps = taps(sw, dw), yTaps = taps(sh, dh)

    function horizontalRow(y: number): Float32Array {
        const cached = horizontal.get(y)
        if (cached) return cached
        const row = freeRows.pop() || new Float32Array(dw * 4)
        for (let x = 0; x < dw; x++) {
            const { first, weights } = xTaps[x]
            let r = 0, g = 0, b = 0, alpha = 0
            for (let j = 0; j < weights.length; j++) {
                const i = (y * sw + first + j) * 4
                const weight = weights[j], opacity = pixels[i + 3] / 255
                r += pixels[i] * opacity * weight
                g += pixels[i + 1] * opacity * weight
                b += pixels[i + 2] * opacity * weight
                alpha += pixels[i + 3] * weight
            }
            const o = x * 4
            row[o] = r
            row[o + 1] = g
            row[o + 2] = b
            row[o + 3] = alpha
        }
        horizontal.set(y, row)
        return row
    }

    const stripeHeight = y1 - y0
    const out = new Uint8ClampedArray(dw * stripeHeight * 4)
    for (let y = y0; y < y1; y++) {
        const { first, weights } = yTaps[y]
        for (const [sourceY, row] of horizontal) {
            if (sourceY < first) {
                horizontal.delete(sourceY)
                freeRows.push(row)
            }
        }
        const rows: Float32Array[] = new Array(weights.length)
        for (let j = 0; j < weights.length; j++) {
            rows[j] = horizontalRow(first + j)
        }
        const outRow = (y - y0) * dw * 4
        for (let x = 0; x < dw; x++) {
            let r = 0, g = 0, b = 0, alpha = 0
            for (let j = 0; j < weights.length; j++) {
                const i = x * 4, weight = weights[j], row = rows[j]
                r += row[i] * weight
                g += row[i + 1] * weight
                b += row[i + 2] * weight
                alpha += row[i + 3] * weight
            }
            const o = outRow + x * 4
            if (alpha > 1e-6) {
                out[o] = (r * 255) / alpha
                out[o + 1] = (g * 255) / alpha
                out[o + 2] = (b * 255) / alpha
                out[o + 3] = alpha
            }
        }
    }
    return out
}

type StripeResult = { y0: number, out: ArrayBuffer }

// Upper bound on worker threads per resize: enough to saturate a typical
// desktop CPU without holding dozens of full-page pixel copies in memory.
const MAX_LANCZOS_THREADS = 8

let workerPool: Worker[] | null = null
let workerPoolSize = 0
let resizeChain: Promise<unknown> = Promise.resolve()

function getThreadCount(height: number): number {
    const hardware = typeof navigator !== "undefined" ? (navigator.hardwareConcurrency || 1) : 1
    return Math.max(1, Math.min(hardware, MAX_LANCZOS_THREADS, height))
}

function getWorkerPool(size: number): Worker[] | null {
    if (workerPool && workerPoolSize === size) {
        return workerPool
    }
    workerPool?.forEach(worker => worker.terminate())
    workerPool = null
    try {
        const source = `const lanczosResize = ${lanczosResize.toString()};
self.onmessage = function (e) {
    const d = e.data;
    const out = lanczosResize(d.pixels, d.sw, d.sh, d.dw, d.dh, d.y0, d.y1);
    self.postMessage({ y0: d.y0, out: out.buffer }, [out.buffer]);
};`
        const url = URL.createObjectURL(new Blob([source], { type: "text/javascript" }))
        try {
            workerPool = Array.from({ length: size }, () => new Worker(url))
        } finally {
            URL.revokeObjectURL(url)
        }
        workerPoolSize = size
        return workerPool
    } catch {
        workerPool = null
        return null
    }
}

function splitRows(height: number, parts: number): [number, number][] {
    const stripes: [number, number][] = []
    const base = Math.floor(height / parts)
    let extra = height % parts
    let y = 0
    for (let i = 0; i < parts; i++) {
        const count = base + (extra > 0 ? 1 : 0)
        if (extra > 0) extra--
        stripes.push([y, y + count])
        y += count
    }
    return stripes
}

async function resizeWithPool(
    pixels: Uint8ClampedArray,
    sw: number,
    sh: number,
    dw: number,
    dh: number,
    pool: Worker[],
): Promise<Uint8ClampedArray> {
    const stripes = splitRows(dh, pool.length)
    const results = await Promise.all(stripes.map(([y0, y1], i) => new Promise<StripeResult>((resolve, reject) => {
        const worker = pool[i]
        worker.onmessage = (e: MessageEvent) => resolve(e.data as StripeResult)
        worker.onerror = e => reject(e)
        const copy = pixels.slice()
        worker.postMessage({ pixels: copy, sw, sh, dw, dh, y0, y1 }, [copy.buffer])
    })))

    const out = new Uint8ClampedArray(dw * dh * 4)
    for (const result of results) {
        out.set(new Uint8ClampedArray(result.out), result.y0 * dw * 4)
    }
    return out
}

// Resizes using every available CPU thread when workers are usable, falling
// back to the synchronous filter otherwise. Calls are serialized because the
// worker pool is reused.
export function lanczosResizeAsync(
    pixels: Uint8ClampedArray,
    sw: number,
    sh: number,
    dw: number,
    dh: number,
): Promise<Uint8ClampedArray> {
    const run = async (): Promise<Uint8ClampedArray> => {
        const threadCount = getThreadCount(dh)
        if (threadCount <= 1 || typeof Worker !== "function") {
            return lanczosResize(pixels, sw, sh, dw, dh)
        }
        const pool = getWorkerPool(threadCount)
        if (!pool) {
            return lanczosResize(pixels, sw, sh, dw, dh)
        }
        try {
            return await resizeWithPool(pixels, sw, sh, dw, dh, pool)
        } catch {
            return lanczosResize(pixels, sw, sh, dw, dh)
        }
    }
    const next = resizeChain.then(run, run)
    resizeChain = next.catch(() => undefined)
    return next
}
