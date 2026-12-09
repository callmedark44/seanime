import { __DEV_SERVER_PORT } from "@/lib/server/config"
import { __isDesktop__ } from "@/types/constants"

declare global {
    interface Window {
        __SEANIME_BASE_PATH__?: string
    }
}

function devOrProd(dev: string, prod: string): string {
    return import.meta.env.MODE === "development" ? dev : prod
}

export function getServerBasePath(): string {
    if (typeof window === "undefined") return ""
    const injected = window.__SEANIME_BASE_PATH__
    if (typeof injected !== "string" || !injected.trim()) return ""
    const normalized = injected.trim().replace(/\/+$/, "")
    return normalized.startsWith("/") ? normalized : `/${normalized}`
}

export function withBasePath(path: string): string {
    const basePath = getServerBasePath()
    if (!basePath) return path
    return path.startsWith("/") ? `${basePath}${path}` : `${basePath}/${path}`
}

export function getAppPathname(pathname: string = typeof window !== "undefined" ? window.location.pathname : "/"): string {
    const basePath = getServerBasePath()
    if (basePath && (pathname === basePath || pathname.startsWith(`${basePath}/`))) {
        return pathname.slice(basePath.length) || "/"
    }
    return pathname
}

export function getServerBaseUrl(removeProtocol: boolean = false): string {
    if (__isDesktop__) {
        let ret = devOrProd(`http://127.0.0.1:${__DEV_SERVER_PORT}`, "http://127.0.0.1:43211")
        if (removeProtocol) {
            ret = ret.replace("http://", "").replace("https://", "")
        }
        return ret
    }

    // DEV ONLY: Hack to allow multiple development servers for the same web server
    // localhost:43210 -> 127.0.0.1:43001
    // 192.168.1.100:43210 -> 127.0.0.1:43002
    // if (import.meta.env.MODE === "development" && window.location.host.includes("localhost")) {
    //     let ret = `http://127.0.0.1:${TESTONLY__DEV_SERVER_PORT2}`
    //     if (removeProtocol) {
    //         ret = ret.replace("http://", "").replace("https://", "")
    //     }
    //     return ret
    // }
    // if (import.meta.env.MODE === "development" && window.location.host.startsWith("192.168")) {
    //     let ret = `http://127.0.0.1:${TESTONLY__DEV_SERVER_PORT3}`
    //     if (removeProtocol) {
    //         ret = ret.replace("http://", "").replace("https://", "")
    //     }
    //     return ret
    // }

    let ret = typeof window !== "undefined"
        ? (`${window?.location?.protocol}//` + devOrProd(`${window?.location?.hostname}:${__DEV_SERVER_PORT}`, window?.location?.host))
        : ""
    ret += getServerBasePath()
    if (removeProtocol) {
        ret = ret.replace("http://", "").replace("https://", "")
    }
    return ret
}
