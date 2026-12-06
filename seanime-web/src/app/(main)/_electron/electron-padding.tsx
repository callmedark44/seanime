import React from "react"

export function ElectronSidebarPaddingMacOS() {
    if (window.electron?.platform !== "darwin") return null

    return (
        <div className="h-4">
            {/* Extra padding for macOS */}
        </div>
    )
}

export function ElectronSidebarPaddingLinux() {
    if (window.electron?.platform !== "linux") return null

    return (
        <div className="h-10">
            {/* Space for the integrated Linux title bar */}
        </div>
    )
}
