import React from "react"
import { lanczosResizeAsync } from "./lanczos"

type Size = { width: number, height: number }

// Size the image will actually occupy on screen for a given object-fit.
function computeDisplayedSize(
    boxWidth: number,
    boxHeight: number,
    naturalWidth: number,
    naturalHeight: number,
    objectFit: string,
): Size {
    switch (objectFit) {
        case "contain": {
            const scale = Math.min(boxWidth / naturalWidth, boxHeight / naturalHeight)
            return { width: naturalWidth * scale, height: naturalHeight * scale }
        }
        case "cover": {
            // shortcut: keeps the full aspect (the browser crops the excess),
            // which is still 1:1 at display scale for the visible region.
            const scale = Math.max(boxWidth / naturalWidth, boxHeight / naturalHeight)
            return { width: naturalWidth * scale, height: naturalHeight * scale }
        }
        case "none":
            return { width: naturalWidth, height: naturalHeight }
        default:
            return { width: boxWidth, height: boxHeight }
    }
}

// useLanczosImage re-renders an <img> at its displayed size with the Lanczos
// filter when it is being downscaled, using all available CPU threads.
// It returns a ref holding the image's original (pre-resize) dimensions.
export function useLanczosImage(
    imageRef: React.RefObject<HTMLImageElement | null>,
    sourceUrl: string | undefined,
    enabled: boolean,
    ready: boolean,
): React.RefObject<Size | null> {
    const originalSizeRef = React.useRef<Size | null>(null)
    const processedRef = React.useRef<{ key: string, objectUrl: string } | null>(null)
    const [layoutVersion, setLayoutVersion] = React.useState(0)

    // A new source invalidates the captured size and the generated bitmap.
    React.useEffect(() => {
        originalSizeRef.current = null
        if (processedRef.current) {
            URL.revokeObjectURL(processedRef.current.objectUrl)
            processedRef.current = null
        }
    }, [sourceUrl])

    // Capture the original size before any replacement happens.
    React.useEffect(() => {
        const image = imageRef.current
        if (!image || !ready || image.naturalWidth <= 0) return
        if (originalSizeRef.current === null) {
            originalSizeRef.current = { width: image.naturalWidth, height: image.naturalHeight }
        }
    }, [imageRef, ready, sourceUrl])

    // Re-run when the displayed box changes (window resize, zoom, double page layout).
    React.useEffect(() => {
        const image = imageRef.current
        if (!image || typeof ResizeObserver !== "function") return
        let timer: ReturnType<typeof setTimeout>
        const observer = new ResizeObserver(() => {
            clearTimeout(timer)
            timer = setTimeout(() => setLayoutVersion(v => v + 1), 150)
        })
        observer.observe(image)
        return () => {
            clearTimeout(timer)
            observer.disconnect()
        }
    }, [imageRef])

    React.useEffect(() => {
        const image = imageRef.current
        const original = originalSizeRef.current
        if (!enabled || !ready || !image || !original || !sourceUrl) return

        let cancelled = false

        const run = async () => {
            const rect = image.getBoundingClientRect()
            if (rect.width < 8 || rect.height < 8) return

            const fit = window.getComputedStyle(image).objectFit || "fill"
            const displayed = computeDisplayedSize(rect.width, rect.height, original.width, original.height, fit)
            const dpr = window.devicePixelRatio || 1
            const targetWidth = Math.min(original.width, Math.max(1, Math.round(displayed.width * dpr)))
            const targetHeight = Math.min(original.height, Math.max(1, Math.round(displayed.height * dpr)))

            // Nothing to gain when the image is not actually being downscaled.
            if (targetWidth >= original.width * 0.9 && targetHeight >= original.height * 0.9) return

            const key = `${sourceUrl}|${targetWidth}x${targetHeight}`
            if (processedRef.current?.key === key) return

            // Read from the original source (the element may already show a resized bitmap).
            const source = new Image()
            source.crossOrigin = "anonymous"
            source.decoding = "async"
            source.src = sourceUrl
            await source.decode()

            const input = document.createElement("canvas")
            input.width = original.width
            input.height = original.height
            const inputCtx = input.getContext("2d", { willReadFrequently: true })
            if (!inputCtx) return
            inputCtx.drawImage(source, 0, 0)
            const { data } = inputCtx.getImageData(0, 0, original.width, original.height)

            const resized = await lanczosResizeAsync(data, original.width, original.height, targetWidth, targetHeight)
            if (cancelled) return

            const output = document.createElement("canvas")
            output.width = targetWidth
            output.height = targetHeight
            const outputCtx = output.getContext("2d")
            if (!outputCtx) return
            const outputData = outputCtx.createImageData(targetWidth, targetHeight)
            outputData.data.set(resized)
            outputCtx.putImageData(outputData, 0, 0)

            const blob = await new Promise<Blob | null>(resolve => output.toBlob(resolve, "image/png"))
            if (!blob || cancelled) return

            const objectUrl = URL.createObjectURL(blob)
            if (processedRef.current) {
                URL.revokeObjectURL(processedRef.current.objectUrl)
            }
            processedRef.current = { key, objectUrl }
            image.src = objectUrl
        }

        run().catch(() => undefined)

        return () => {
            cancelled = true
        }
    }, [enabled, ready, sourceUrl, layoutVersion, imageRef])

    // Release the generated bitmap on unmount.
    React.useEffect(() => () => {
        if (processedRef.current) {
            URL.revokeObjectURL(processedRef.current.objectUrl)
        }
        processedRef.current = null
    }, [])

    return originalSizeRef
}
