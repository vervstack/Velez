import {Fragment} from "react";
import {useNavigate} from "react-router-dom";

import cls from "@/pages/service/widgets/ServiceInstancesTab/ServiceInstancesTab.module.css";
import type {DockerContainer} from "@/app/api/velez";
import {Routes} from "@/app/router/Routes.ts";
import Button from "@/components/base/Button.tsx";
import StatusDot from "@/components/base/StatusDot.tsx";
import QueryErrorState from "@/components/complex/QueryErrorState/QueryErrorState.tsx";
import SkeletonLoader from "@/components/base/SkeletonLoader.tsx";
import {mapContainerStatusToDot, containerStatusLabel} from "@/processes/mappings/containers.ts";
import {serviceContainerFilter, useListContainersQuery} from "@/processes/queries/containers.ts";
import {useNetworkStatusQuery} from "@/processes/queries/networks.ts";
import {groupContainers, LayoutEntry, LayoutItem} from "@/pages/services/processes/groupContainers.ts";

interface Props {
    serviceName: string;
}

export default function ServiceInstancesTab({serviceName}: Props) {
    const navigate = useNavigate();
    const containersQuery = useListContainersQuery(serviceContainerFilter(serviceName));
    const networkStatusQuery = useNetworkStatusQuery();

    if (containersQuery.isLoading) return <SkeletonLoader shape="block" height="12rem"/>;
    if (containersQuery.isError) {
        return <QueryErrorState message="Failed to load containers." onRetry={containersQuery.refetch}/>;
    }

    const containers = containersQuery.data?.containers ?? [];
    if (containers.length === 0) return <div className={cls.Empty}>No containers</div>;

    function renderEntries(items: DockerContainer[]) {
        return groupContainers(items).map(function renderEntry(entry, index) {
            return <Fragment key={entryKey(entry, index)}>{renderLayoutGroup(entry, openContainer)}</Fragment>;
        });
    }

    function openContainer(id: string) {
        navigate(Routes.Container + "/" + id);
    }

    if (networkStatusQuery.data?.isClusterMode !== true) {
        return <div className={cls.Groups}>{renderEntries(containers)}</div>;
    }

    const containersByNode = new Map<string, DockerContainer[]>();
    containers.forEach(function placeByNode(container) {
        const nodeName = container.nodeName || "unknown node";
        const nodeContainers = containersByNode.get(nodeName) ?? [];
        nodeContainers.push(container);
        containersByNode.set(nodeName, nodeContainers);
    });

    return (
        <div className={cls.NodeGroups}>
            {[...containersByNode.entries()].map(function renderNode([nodeName, nodeContainers]) {
                return (
                    <section className={cls.NodeGroup} key={nodeName}>
                        <h2 className={cls.NodeTitle}>{nodeName} <span>{nodeContainers.length}</span></h2>
                        <div className={cls.Groups}>{renderEntries(nodeContainers)}</div>
                    </section>
                );
            })}
        </div>
    );
}

function renderLayoutGroup(entry: LayoutEntry, onOpen: (id: string) => void) {
    if (entry.kind === "compose") {
        return (
            <section className={cls.Group}>
                <h3 className={cls.GroupTitle}>Compose · {entry.project}</h3>
                <div className={cls.Rows}>
                    {entry.items.map(function renderComposeItem(item, index) {
                        return <Fragment key={layoutItemKey(item, index)}>{renderLayoutRows(item, onOpen)}</Fragment>;
                    })}
                </div>
            </section>
        );
    }

    return (
        <section className={cls.Group}>
            <h3 className={cls.GroupTitle}>{entry.kind === "network" ? "Shared network" : "Container"}</h3>
            <div className={cls.Rows}>{renderLayoutRows(entry, onOpen)}</div>
        </section>
    );
}

function renderLayoutRows(item: LayoutItem, onOpen: (id: string) => void) {
    const containers = item.kind === "network" ? [item.root, ...item.members] : [item.container];
    return <>{containers.map(function renderContainer(container, index) {
        return <Fragment key={container.id || `${container.name ?? "container"}-${index}`}>
            {renderContainerRow(container, onOpen)}
        </Fragment>;
    })}</>;
}

function renderContainerRow(container: DockerContainer, onOpen: (id: string) => void) {
    return (
        <Button variant="ghost" fullWidth borderless nopadding onClick={function open() {
            onOpen(container.id ?? "");
        }}>
            <span className={cls.RowContents}>
                <span className={cls.ContainerName}>{container.name || container.id}</span>
                <span className={cls.Image}>{container.imageName || "—"}</span>
                <span className={cls.Status}>
                    <StatusDot
                        status={mapContainerStatusToDot(container.status)}
                        tooltip={containerStatusLabel(container.status)}
                    />
                    {containerStatusLabel(container.status)}
                </span>
            </span>
        </Button>
    );
}

function entryKey(entry: LayoutEntry, index: number): string {
    if (entry.kind === "compose") return `compose:${entry.project}`;
    return layoutItemKey(entry, index);
}

function layoutItemKey(item: LayoutItem, index: number): string {
    return item.kind === "network" ? item.root.id ?? `network-${index}` : item.container.id ?? `container-${index}`;
}
