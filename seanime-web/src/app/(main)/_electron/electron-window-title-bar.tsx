import { vc_isFullscreen } from "@/app/(main)/_features/video-core/video-core-atoms"
import { mc_isFullscreen } from "@/app/(main)/_features/mpv-core/mpv-core.atoms"
import { IconButton } from "@/components/ui/button"
import { useAtomValue } from "jotai"
import React from "react"
import { VscChromeClose, VscChromeMaximize, VscChromeMinimize, VscChromeRestore } from "react-icons/vsc"

type ElectronWindowTitleBarProps = {
    children?: React.ReactNode
}

export function ElectronWindowTitleBar(props: ElectronWindowTitleBarProps) {
    const {
        children,
        ...rest
    } = props

    const videoCore_isFullscreen = useAtomValue(vc_isFullscreen)
    const mpvCore_isFullscreen = useAtomValue(mc_isFullscreen)
    const playerIsFullscreen = videoCore_isFullscreen || mpvCore_isFullscreen

    const [showControls, setShowControls] = React.useState(true)
    const [displayDragRegion, setDisplayDragRegion] = React.useState(true)
    const [maximized, setMaximized] = React.useState(false)
    const [isFullscreen, setIsFullscreen] = React.useState(false)
    const [currentPlatform, setCurrentPlatform] = React.useState("")

    // Handle window control actions
    function handleMinimize() {
        if (window.electron?.window) {
            window.electron.window.minimize()
        }
    }

    function toggleMaximized() {
        if (window.electron?.window) {
            window.electron.window.toggleMaximize()
        }
    }

    function handleClose() {
        if (window.electron?.window) {
            window.electron.window.close()
        }
    }

    // Check fullscreen state
    function onFullscreenChange() {
        if (window.electron?.window) {
            window.electron.window.isFullscreen().then((fullscreen: boolean) => {
                setIsFullscreen(fullscreen)
                setShowControls(!fullscreen)
                setDisplayDragRegion(!fullscreen)
            })
        }
    }

    React.useEffect(() => {
        // Get platform
        if (window.electron) {
            setCurrentPlatform(window.electron.platform)
        }

        if (window.electron?.window) {
            window.electron.window.isMaximized().then(setMaximized)
            window.electron.window.isFullscreen().then((isFullscreen) => {
                setIsFullscreen(isFullscreen)
                setShowControls(!isFullscreen)
                setDisplayDragRegion(!isFullscreen)
            })
        }

        // Setup window event listeners
        const removeMaximizedListener = window.electron?.on("window:maximized", () => {
            setMaximized(true)
        })

        const removeUnmaximizedListener = window.electron?.on("window:unmaximized", () => {
            setMaximized(false)
        })

        const removeFullscreenListener = window.electron?.on("window:fullscreen", (isFullscreen: boolean) => {
            setIsFullscreen(isFullscreen)
            setShowControls(!isFullscreen)
            setDisplayDragRegion(!isFullscreen)
        })

        // Check window capabilities
        // if (window.electron?.window) {
        //     Promise.all([
        //         window.electron.window.isMinimizable(),
        //         window.electron.window.isMaximizable(),
        //         window.electron.window.isClosable(),
        //         window.electron.window.isMaximized()
        //     ]).then(([minimizable, maximizable, closable, isMaximized]) => {
        //         setMaximized(isMaximized)
        //         setShowControls(minimizable || maximizable || closable)
        //     })
        // }

        document.addEventListener("fullscreenchange", onFullscreenChange)

        // Cleanup
        return () => {
            if (removeMaximizedListener) removeMaximizedListener()
            if (removeUnmaximizedListener) removeUnmaximizedListener()
            if (removeFullscreenListener) removeFullscreenListener()
            document.removeEventListener("fullscreenchange", onFullscreenChange)
        }
    }, [])

    React.useEffect(() => {
        if (currentPlatform !== "linux") return
        document.documentElement.classList.toggle("electron-window-fullbleed", maximized || isFullscreen)
    }, [currentPlatform, maximized, isFullscreen])

    const isWindows = currentPlatform === "win32"
    const isMacOS = currentPlatform === "darwin"
    const isLinux = currentPlatform === "linux"

    if (!(isWindows || isMacOS || isLinux)) return null
    if (isLinux && playerIsFullscreen) return null

    return (
        <div
            className="__electron-window-title-bar scroll-locked-offset bg-transparent fixed top-0 left-0 h-10 z-[9999] w-full bg-opacity-90 flex pointer-events-[all]"
            style={{
                pointerEvents: "all",
            }}
        >
            {(isLinux && showControls) && (
                <div
                    className="order-2 flex h-10 items-center gap-2 pl-3 pr-4"
                    style={{ WebkitAppRegion: "no-drag" } as any}
                >
                    <button
                        type="button"
                        aria-label="Minimize window"
                        title="Minimize"
                        className="group flex size-3 items-center justify-center rounded-full bg-[#febc2e] text-black/60 ring-1 ring-inset ring-black/20 transition-[filter] hover:brightness-110 active:brightness-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70"
                        onClick={handleMinimize}
                    >
                        <VscChromeMinimize className="size-2 opacity-0 transition-opacity group-hover:opacity-70" />
                    </button>
                    <button
                        type="button"
                        aria-label={maximized ? "Restore window" : "Maximize window"}
                        title={maximized ? "Restore" : "Maximize"}
                        className="group flex size-3 items-center justify-center rounded-full bg-[#28c840] text-black/60 ring-1 ring-inset ring-black/20 transition-[filter] hover:brightness-110 active:brightness-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70"
                        onClick={toggleMaximized}
                    >
                        {maximized
                            ? <VscChromeRestore className="size-2 opacity-0 transition-opacity group-hover:opacity-70" />
                            : <VscChromeMaximize className="size-2 opacity-0 transition-opacity group-hover:opacity-70" />}
                    </button>
                    <button
                        type="button"
                        aria-label="Close window"
                        title="Close"
                        className="group flex size-3 items-center justify-center rounded-full bg-[#ff5f57] text-black/60 ring-1 ring-inset ring-black/20 transition-[filter] hover:brightness-110 active:brightness-90 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white/70"
                        onClick={handleClose}
                    >
                        <VscChromeClose className="size-2 opacity-0 transition-opacity group-hover:opacity-70" />
                    </button>
                </div>
            )}
            {displayDragRegion &&
                <div className="flex flex-1 cursor-grab active:cursor-grabbing" style={{ WebkitAppRegion: "drag" } as any}></div>}
            {(isWindows && showControls && !playerIsFullscreen) &&
                <div className="flex h-10 items-center justify-center gap-1 mr-2 !cursor-default">
                    <IconButton
                        className="outline-none !border-0 w-11 size-8 rounded-lg duration-0 shadow-none text-white hover:text-white bg-transparent hover:bg-[rgba(255,255,255,0.05)] active:text-white active:bg-[rgba(255,255,255,0.1)]"
                        icon={<VscChromeMinimize className="text-[0.95rem]" />}
                        onClick={handleMinimize}
                        tabIndex={-1}
                    />
                    <IconButton
                        className="outline-none !border-0 w-11 size-8 rounded-lg duration-0 shadow-none text-white hover:text-white bg-transparent hover:bg-[rgba(255,255,255,0.05)] active:text-white active:bg-[rgba(255,255,255,0.1)]"
                        icon={maximized ? <VscChromeRestore className="text-[0.95rem]" /> : <VscChromeMaximize className="text-[0.95rem]" />}
                        onClick={toggleMaximized}
                        tabIndex={-1}
                    />
                    <IconButton
                        className="outline-none !border-0 w-11 size-8 rounded-lg duration-0 shadow-none text-white hover:text-white bg-transparent hover:bg-red-500 active:bg-red-600 active:text-white"
                        icon={<VscChromeClose className="text-[0.95rem]" />}
                        onClick={handleClose}
                        tabIndex={-1}
                    />
                </div>}
        </div>
    )
}
