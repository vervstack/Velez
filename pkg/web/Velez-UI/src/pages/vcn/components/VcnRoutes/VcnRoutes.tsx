import {Button, Toggle} from "@vervstack/chures"

import type {VcnRoute} from "@/app/api/velez/verv_closed_network.pb.ts"
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx"
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx"
import {confirmVcnAction} from "@/pages/vcn/processes/confirmVcnAction.tsx"
import {useDeleteVcnRouteMutation, useSetVcnRouteEnabledMutation, useVcnRoutesQuery} from "@/processes/queries/vcn.ts"
import cls from "@/pages/vcn/components/VcnManagement.module.css"

interface Props {
    networkId: string
}

export default function VcnRoutes({networkId}: Props) {
    const query = useVcnRoutesQuery(networkId)
    const setRouteEnabled = useSetVcnRouteEnabledMutation(networkId)
    const deleteRoute = useDeleteVcnRouteMutation(networkId)
    const isUpdating = setRouteEnabled.isPending || deleteRoute.isPending

    function handleRetry() {
        setRouteEnabled.reset()
        deleteRoute.reset()
        void query.refetch()
    }

    function renderRoute(route: VcnRoute) {
        const {id, prefix, nodeName, nodeId, advertised: isAdvertised, enabled: isEnabled} = route
        const isActionDisabled = !id || isUpdating

        function handleToggle(isNextEnabled: boolean) {
            if (!id) return

            deleteRoute.reset()
            setRouteEnabled.mutate({routeId: id, isEnabled: isNextEnabled})
        }

        function handleDelete() {
            if (!id) return

            confirmVcnAction({
                title: "Delete route",
                message: `Delete the route ${prefix || id}${nodeName ? ` from ${nodeName}` : ""}?`,
                confirmLabel: "Delete route",
                onConfirm: function deleteConfirmedRoute() {
                    setRouteEnabled.reset()
                    return deleteRoute.mutateAsync(id)
                },
            })
        }

        return (
            <tr key={id || `${nodeId}:${prefix}`}>
                <th className={cls.Mono} scope="row">{prefix || "—"}</th>
                <td>{nodeName || nodeId || "—"}</td>
                <td>{isAdvertised ? "Yes" : "No"}</td>
                <td>
                    <Toggle
                        checked={Boolean(isEnabled)}
                        onChange={handleToggle}
                        label="Enabled"
                        disabled={isActionDisabled}
                    />
                </td>
                <td>
                    <Button variant="danger" disabled={isActionDisabled} onClick={handleDelete}>Delete</Button>
                </td>
            </tr>
        )
    }

    function renderHeader() {
        return (
            <thead>
                <tr>
                    <th scope="col">Prefix</th>
                    <th scope="col">Node name</th>
                    <th scope="col">Advertised</th>
                    <th scope="col">Enabled</th>
                    <th scope="col">Actions</th>
                </tr>
            </thead>
        )
    }

    function renderContent() {
        if (query.isLoading) return <SkeletonLoader shape="card" height="5rem"/>
        if (query.isError) {
            return <QueryErrorState message={query.error.message || "Failed to load routes."} onRetry={handleRetry}/>
        }

        const routes = query.data ?? []
        if (!routes.length) return <p className={cls.EmptyMessage}>No routes are advertised on this network.</p>

        return (
            <div className={cls.TableWrapper}>
                <table className={cls.Table} aria-label="Network routes">
                    {renderHeader()}
                    <tbody>{routes.map(renderRoute)}</tbody>
                </table>
            </div>
        )
    }

    function renderMutationError() {
        if (query.isError) return null

        const error = setRouteEnabled.error ?? deleteRoute.error
        if (!error) return null

        return <QueryErrorState message={error.message || "Failed to update routes."} onRetry={handleRetry}/>
    }

    return (
        <section className={`${cls.SectionContainer} ${cls.Panel}`} aria-label="Routes">
            <h2 className={cls.Title}>Routes</h2>
            {renderMutationError()}
            {renderContent()}
        </section>
    )
}
