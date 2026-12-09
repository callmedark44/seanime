import assert from "node:assert/strict"
import { test } from "node:test"
import { buildDoubleTakeArgs } from "../dist/main/doubletake.js"

test("builds Double Take arguments", () => {
    assert.deepEqual(
        buildDoubleTakeArgs({ target: "192.168.1.20", windowName: "Seanime", bitrate: 8000, fps: 60 }),
        ["-target", "192.168.1.20", "-x11-window-name", "Seanime", "-bitrate", "8000", "-fps", "60"],
    )
})

test("omits empty Double Take arguments", () => {
    assert.deepEqual(buildDoubleTakeArgs({ target: " ", windowName: "", bitrate: 0, fps: 0 }), [])
})
