import { useServerMutation, useServerQuery } from "@/api/client/requests"
import { ConnectDLNADevice_Variables, ControlDLNADevice_Variables, LoadMediaOnDLNADevice_Variables } from "@/api/generated/endpoint.types"
import { API_ENDPOINTS } from "@/api/generated/endpoints"
import { DLNADevice, DLNAStatus } from "@/api/generated/types"
import { useQueryClient } from "@tanstack/react-query"

export function useGetDLNADevices(enabled: boolean) {
    return useServerQuery<DLNADevice[]>({
        endpoint: API_ENDPOINTS.DLNA.GetDLNADevices.endpoint,
        method: API_ENDPOINTS.DLNA.GetDLNADevices.methods[0],
        queryKey: [API_ENDPOINTS.DLNA.GetDLNADevices.key],
        enabled,
    })
}

export function useGetDLNAStatus(enabled: boolean) {
    return useServerQuery<DLNAStatus>({
        endpoint: API_ENDPOINTS.DLNA.GetDLNAStatus.endpoint,
        method: API_ENDPOINTS.DLNA.GetDLNAStatus.methods[0],
        queryKey: [API_ENDPOINTS.DLNA.GetDLNAStatus.key],
        enabled,
    })
}

export function useConnectDLNADevice() {
    const queryClient = useQueryClient()
    return useServerMutation<boolean, ConnectDLNADevice_Variables>({
        endpoint: API_ENDPOINTS.DLNA.ConnectDLNADevice.endpoint,
        method: API_ENDPOINTS.DLNA.ConnectDLNADevice.methods[0],
        mutationKey: [API_ENDPOINTS.DLNA.ConnectDLNADevice.key],
        onSuccess: async () => {
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.DLNA.GetDLNAStatus.key] })
        },
    })
}

export function useDisconnectDLNADevice() {
    const queryClient = useQueryClient()
    return useServerMutation<boolean>({
        endpoint: API_ENDPOINTS.DLNA.DisconnectDLNADevice.endpoint,
        method: API_ENDPOINTS.DLNA.DisconnectDLNADevice.methods[0],
        mutationKey: [API_ENDPOINTS.DLNA.DisconnectDLNADevice.key],
        onSuccess: async () => {
            await queryClient.invalidateQueries({ queryKey: [API_ENDPOINTS.DLNA.GetDLNAStatus.key] })
        },
    })
}

export function useLoadMediaOnDLNADevice() {
    return useServerMutation<boolean, LoadMediaOnDLNADevice_Variables>({
        endpoint: API_ENDPOINTS.DLNA.LoadMediaOnDLNADevice.endpoint,
        method: API_ENDPOINTS.DLNA.LoadMediaOnDLNADevice.methods[0],
        mutationKey: [API_ENDPOINTS.DLNA.LoadMediaOnDLNADevice.key],
    })
}

export function useControlDLNADevice() {
    return useServerMutation<boolean, ControlDLNADevice_Variables>({
        endpoint: API_ENDPOINTS.DLNA.ControlDLNADevice.endpoint,
        method: API_ENDPOINTS.DLNA.ControlDLNADevice.methods[0],
        mutationKey: [API_ENDPOINTS.DLNA.ControlDLNADevice.key],
    })
}
