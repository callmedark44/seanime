import { SERVER_AUTH_TOKEN_STORAGE_KEY } from "@/app/(main)/_atoms/server-status.atoms"
import { getServerBaseUrl } from "@/api/client/server-url"
import { createServerPasswordHMACAuth } from "@/lib/server/hmac-auth"

const IMAGE_PROXY_ENDPOINT = "/api/v1/image-proxy"

let imageProxyToken: { password: string; token: string; expiresAt: number } | null = null

function getImageProxyToken(password: string): string {
    const now = Math.floor(Date.now() / 1000)
    if (imageProxyToken && imageProxyToken.password === password && imageProxyToken.expiresAt > now + 60) {
        return imageProxyToken.token
    }
    const token = createServerPasswordHMACAuth(password).generateTokenSync(IMAGE_PROXY_ENDPOINT)
    imageProxyToken = { password, token, expiresAt: now + 60 * 60 }
    return token
}

function withResizeParams(url: string, opts?: { width?: number; height?: number }) {
    if (!opts?.width && !opts?.height) {
        return url
    }
    const parsed = new URL(url, "http://localhost")
    if (opts.width) {
        parsed.searchParams.set("w", String(opts.width))
    }
    if (opts.height) {
        parsed.searchParams.set("h", String(opts.height))
    }
    const result = parsed.toString()
    return url.startsWith("/") ? result.replace("http://localhost", "") : result
}

function getStoredPasswordsToken(): string | undefined {
    if (typeof window === "undefined") return undefined
    const stored = window.localStorage.getItem(SERVER_AUTH_TOKEN_STORAGE_KEY)
    if (!stored) return undefined
    let password: string | null = stored
    try {
        password = JSON.parse(stored) as string
    }
    catch {
    }
    return password ? getImageProxyToken(password) : undefined
}

// Single builder for image-proxy URLs (covers, manga pages, provider images).
export function buildImageProxyUrl(url: string, opts?: { width?: number, height?: number, headers?: Record<string, string>, token?: string }): string {
    const params = new URLSearchParams({ url })
    if (opts?.width) {
        params.set("w", String(opts.width))
    }
    if (opts?.height) {
        params.set("h", String(opts.height))
    }
    if (opts?.headers && Object.keys(opts.headers).length > 0) {
        params.set("headers", JSON.stringify(opts.headers))
    }
    const token = opts && "token" in opts ? opts.token : getStoredPasswordsToken()
    if (token) {
        params.set("token", token)
    }
    return `${getServerBaseUrl()}${IMAGE_PROXY_ENDPOINT}?${params.toString()}`
}

function proxyImageUrl(url: string, opts?: { width?: number; height?: number }): string {
    const base = getServerBaseUrl()
    const proxyUrlPrefix = `${base}${IMAGE_PROXY_ENDPOINT}`
    if (url.startsWith(proxyUrlPrefix) || url.startsWith(IMAGE_PROXY_ENDPOINT)) {
        return withResizeParams(url, opts)
    }
    if (base && url.startsWith(base)) {
        return url
    }

    return buildImageProxyUrl(url, opts)
}

export function getImageUrl(path: string, opts?: { width?: number; height?: number }) {
    if (!path) {
        return path
    }

    if (path.startsWith("{{LOCAL_ASSETS}}")) {
        return `${getServerBaseUrl()}/${path.replace("{{LOCAL_ASSETS}}", "offline-assets")}`
    }

    if (path.startsWith(IMAGE_PROXY_ENDPOINT)) {
        return withResizeParams(path, opts)
    }

    if (/^https?:\/\//i.test(path)) {
        return proxyImageUrl(path, opts)
    }

    return path
}

export function getAssetUrl(path: string) {
    let p = path.replaceAll("\\", "/")

    if (p.startsWith("/")) {
        p = p.substring(1)
    }

    p = encodeURIComponent(p).replace(/\(/g, "%28").replace(/\)/g, "%29")

    if (p.startsWith("{{LOCAL_ASSETS}}")) {
        return `${getServerBaseUrl()}/${p.replace("{{LOCAL_ASSETS}}", "offline-assets")}`
    }

    return `${getServerBaseUrl()}/assets/${p}`
}

export function legacy_getAssetUrl(path: string) {
    let p = path.replaceAll("\\", "/")

    if (p.startsWith("/")) {
        p = p.substring(1)
    }

    p = encodeURIComponent(p).replace(/\(/g, "%28").replace(/\)/g, "%29")

    return `${getServerBaseUrl()}/assets/${p}`
}
