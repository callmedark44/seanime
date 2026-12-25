import { getServerBaseUrl, withBasePath } from "@/api/client/server-url"
import { serverAuthTokenAtom } from "@/app/(main)/_atoms/server-status.atoms"
import { defineSchema, Field, Form } from "@/components/ui/form"
import { Modal } from "@/components/ui/modal"
import { useAtom } from "jotai"
import React, { useState } from "react"

export function ServerAuth() {

    const [, setAuthToken] = useAtom(serverAuthTokenAtom)
    const [loading, setLoading] = useState(false)

    return (<>
        <Modal
            title="Password required"
            description="This Seanime server requires authentication."
            open={true}
            onOpenChange={(v) => {}}
            overlayClass="bg-opacity-100 bg-gray-900"
            contentClass="border focus:outline-none focus-visible:outline-none outline-none"
            hideCloseButton
        >
            <Form
                schema={defineSchema(({ z }) => z.object({
                    password: z.string().min(1, "Password is required"),
                }))}
                onSubmit={async data => {
                    setLoading(true)
                    // Exchange the password for a random API token; the
                    // password (or its hash) is never stored or sent again.
                    try {
                        const res = await fetch(`${getServerBaseUrl()}/api/v1/server-auth/login`, {
                            method: "POST",
                            headers: { "Content-Type": "application/json" },
                            body: JSON.stringify({ password: data.password }),
                        })
                        const json = await res.json().catch(() => null)
                        const token = json?.data?.token
                        if (!res.ok || !token) {
                            setLoading(false)
                            return
                        }
                        setAuthToken(token)
                    }
                    catch {
                        setLoading(false)
                        return
                    }
                    React.startTransition(() => {
                        window.location.href = withBasePath("/")
                        setLoading(false)
                    })
                }}
            >
                <Field.Text
                    type="password"
                    name="password"
                    label="Enter the password"
                    fieldClass=""
                />
                <Field.Submit showLoadingOverlayOnSuccess loading={loading}>Continue</Field.Submit>
            </Form>
        </Modal>
    </>)
}
