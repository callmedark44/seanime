import { Checkbox } from "@/components/ui/checkbox"
import { cn } from "@/components/ui/core/styling"
import { Separator } from "@/components/ui/separator"
import { upath } from "@/lib/helpers/upath"
import React from "react"

type FilepathSelectorProps = {
    filepaths: string[]
    allFilepaths: string[]
    onFilepathSelected: React.Dispatch<React.SetStateAction<string[]>>
    showFullPath?: boolean
} & React.ComponentPropsWithoutRef<"div">

export function FilepathSelector(props: FilepathSelectorProps) {

    const {
        filepaths,
        allFilepaths,
        onFilepathSelected,
        showFullPath,
        className,
        ...rest
    } = props

    const allFilesChecked = filepaths.length === allFilepaths.length

    // Drag-paint: dragging across rows paints the initial toggle state.
    const dragModeRef = React.useRef<"select" | "deselect" | null>(null)
    const dragMovedRef = React.useRef(false)

    const paintPath = React.useCallback((path: string, mode: "select" | "deselect") => {
        onFilepathSelected(prev => {
            if (mode === "select") {
                return prev.includes(path) ? prev : [...prev, path]
            }
            return prev.filter(p => p !== path)
        })
    }, [onFilepathSelected])

    React.useEffect(() => {
        const stop = () => {
            dragModeRef.current = null
            if (dragMovedRef.current) {
                window.setTimeout(() => {
                    dragMovedRef.current = false
                }, 0)
            }
        }
        window.addEventListener("pointerup", stop)
        window.addEventListener("pointercancel", stop)
        return () => {
            window.removeEventListener("pointerup", stop)
            window.removeEventListener("pointercancel", stop)
        }
    }, [])

    return (
        <>
            <div
                className={cn(
                    "overflow-y-auto px-2 space-y-1",
                    className,
                )} {...rest}>

                <div className="">
                    <Checkbox
                        label="Select all files"
                        value={allFilesChecked ? true : filepaths.length === 0 ? false : "indeterminate"}
                        onValueChange={checked => {
                            if (typeof checked === "boolean") {
                                onFilepathSelected(checked ? allFilepaths : [])
                            }
                        }}
                        fieldClass="w-[fit-content]"
                    />
                </div>

                <Separator />

                <div className="divide-[--border] divide-y">
                    {allFilepaths?.toSorted((a, b) => a.localeCompare(b)).map((path, index) => (
                        <div
                            key={`${path}-${index}`}
                            className="py-2 select-none"
                            onPointerDown={(e) => {
                                if (e.button !== 0) return
                                dragModeRef.current = filepaths.includes(path) ? "deselect" : "select"
                                dragMovedRef.current = false
                            }}
                            onPointerEnter={() => {
                                const mode = dragModeRef.current
                                if (!mode) return
                                dragMovedRef.current = true
                                paintPath(path, mode)
                            }}
                        >
                            <div className="flex items-center">
                                <Checkbox
                                    label={<span className={cn("", showFullPath && "text-[--muted]")}>
                                        {showFullPath ? path.replace(upath.basename(path), "") : upath.basename(path)}{showFullPath &&
                                        <span className="text-[--foreground]">{upath.basename(path)}</span>}
                                    </span>}
                                    value={filepaths.includes(path)}
                                    onValueChange={checked => {
                                        if (typeof checked === "boolean") {
                                            onFilepathSelected(prev => checked
                                                ? [...prev, path]
                                                : prev.filter(p => p !== path),
                                            )
                                        }
                                    }}
                                    labelClass="break-all tracking-wide text-sm"
                                    fieldLabelClass="break-all"
                                    fieldClass="w-[fit-content]"
                                />
                            </div>
                        </div>
                    ))}
                </div>
            </div>
        </>
    )
}
