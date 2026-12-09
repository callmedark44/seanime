import { ChildProcess, spawn } from "node:child_process"
import fs from "node:fs"
import os from "node:os"
import path from "node:path"

export type DoubleTakeStartOptions = {
    target?: string
    code?: string
    windowName?: string
    bitrate?: number
    fps?: number
    binaryPath?: string
}

export type DoubleTakeStatus = {
    available: boolean
    running: boolean
    pid?: number
    startedAt?: number
    error?: string
}

export function getDoubleTakeBinaryPath(binaryPath?: string): string {
    return binaryPath || process.env.SEANIME_DOUBLETAKE_PATH || path.join(os.homedir(), ".local", "bin", "doubletake")
}

export function buildDoubleTakeArgs(options: DoubleTakeStartOptions): string[] {
    const args: string[] = []
    if (options.target?.trim()) args.push("-target", options.target.trim())
    if (options.windowName?.trim()) args.push("-x11-window-name", options.windowName.trim())
    if (options.bitrate && options.bitrate > 0) args.push("-bitrate", String(options.bitrate))
    if (options.fps && options.fps > 0) args.push("-fps", String(options.fps))
    return args
}

export class DoubleTakeManager {
    private child: ChildProcess | null = null
    private startedAt?: number
    private lastError?: string
    private onChange?: (status: DoubleTakeStatus) => void

    setOnChange(callback: (status: DoubleTakeStatus) => void) {
        this.onChange = callback
    }

    getStatus(): DoubleTakeStatus {
        return {
            available: fs.existsSync(getDoubleTakeBinaryPath()),
            running: !!this.child && !this.child.killed,
            pid: this.child?.pid,
            startedAt: this.startedAt,
            error: this.lastError,
        }
    }

    start(options: DoubleTakeStartOptions): DoubleTakeStatus {
        this.lastError = undefined
        if (this.child && !this.child.killed) {
            return this.getStatus()
        }

        const binaryPath = getDoubleTakeBinaryPath(options.binaryPath)
        if (!fs.existsSync(binaryPath)) {
            this.lastError = `Double Take not found at ${binaryPath}`
            return this.emit()
        }

        const env: NodeJS.ProcessEnv = { ...process.env }
        if (options.code?.trim()) {
            env.DOUBLETAKE_CODE = options.code.trim()
        } else {
            delete env.DOUBLETAKE_CODE
        }

        const child = spawn(binaryPath, buildDoubleTakeArgs(options), {
            env,
            stdio: ["ignore", "pipe", "pipe"],
        })
        this.child = child
        this.startedAt = Date.now()

        child.stdout?.on("data", () => {})
        child.stderr?.on("data", () => {})
        child.on("error", (error) => {
            this.lastError = error.message
            this.child = null
            this.startedAt = undefined
            this.emit()
        })
        child.on("exit", (code, signal) => {
            if (code !== 0 && signal !== "SIGTERM") {
                this.lastError = `Double Take exited (${code ?? signal})`
            }
            this.child = null
            this.startedAt = undefined
            this.emit()
        })

        return this.emit()
    }

    stop(): DoubleTakeStatus {
        const child = this.child
        this.child = null
        this.startedAt = undefined
        if (child && !child.killed) {
            child.kill("SIGTERM")
            setTimeout(() => {
                if (!child.killed) child.kill("SIGKILL")
            }, 3000).unref?.()
        }
        return this.emit()
    }

    private emit(): DoubleTakeStatus {
        const status = this.getStatus()
        this.onChange?.(status)
        return status
    }
}
