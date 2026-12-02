import {useMemo} from 'react';
import {UseQueryResult} from '@tanstack/react-query';

import cls from '@/pages/controlplane/ControlPlanePage.module.css';

import {ListNodesResponse, NodeStatus, VervPluginType} from "@/app/api/velez";

import StatCard, {Level} from '@/components/base/StatCard';
import SectionLabel from '@/components/base/SectionLabel';
import Button from '@/components/base/Button';
import NodesPanel from '@/widgets/controlplane/NodesPanel';
import PluginMatrix, {type MatrixPlugin} from '@/widgets/controlplane/PluginMatrix';
import SkeletonNodeCard from '@/components/node/SkeletonNodeCard';

import {ListNodesQuery, ListPluginsQuery, NodeHardwareQuery} from '@/processes/queries/control_plane';
import {useDialog} from '@/app/hooks/dialog/Dialog';
import SelfRedeployDialog from '@/dialogs/SelfRedeployDialog/SelfRedeployDialog';
import {VervPlugin} from '@/model/services/VervPlugins';

function isControlPlanePlugin(plugin: VervPlugin): plugin is MatrixPlugin {
    return plugin.type !== VervPluginType.headscale;
}

export default function ControlPlanePage() {

    const nodesQuery = ListNodesQuery();

    const pluginsQuery = ListPluginsQuery();
    const plugins = useMemo(() => (pluginsQuery.data || []).filter(isControlPlanePlugin), [pluginsQuery.data]);

    NodeHardwareQuery();

    const {OpenDialog} = useDialog();

    function handleSelfRedeploy() {
        OpenDialog(<SelfRedeployDialog/>);
    }

    return (
        <div className={cls.ControlPlanePageContainer}>
            <StatsGrid
                nodesQuery={nodesQuery}/>

            <div className={cls.SectionHeader}>
                <SectionLabel>Nodes</SectionLabel>
                <Button onClick={handleSelfRedeploy}>Self redeploy</Button>
            </div>

            <NodeList
                nodesQuery={nodesQuery}
                plugins={plugins}
            />

            <PluginsList
                plugins={plugins}
                nodesQuery={nodesQuery}
            />

        </div>
    );
}

interface StatsGridProps {
    nodesQuery: UseQueryResult<void | ListNodesResponse, Error>;
}

function StatsGrid({nodesQuery}: StatsGridProps) {
    const nodes = nodesQuery.data?.nodes || [];

    const onlineCount = nodes
        .filter(n => n.status === NodeStatus.NodeStatus_Online).length;
    const degradedCount = nodes
        .filter(n => n.status === NodeStatus.NodeStatus_Degraded).length;

    const offlineCount = nodes
        .filter(n => n.status === NodeStatus.NodeStatus_Offline).length;
    return (
        <div className={cls.StatsGridContainer}>
            <StatCard value={nodes.length}
                      label="Total nodes"
                      level={Level.INFO}
            />
            <StatCard value={onlineCount}
                      label="Online"
                      level={Level.Good}
            />
            <StatCard value={degradedCount}
                      label="Degraded"
                      level={Level.WARN}
            />
            <StatCard value={offlineCount}
                      label="Offline"
                      level={offlineCount == 0 ? Level.INFO : Level.ERROR}
            />
        </div>
    )
}

interface NodeListProps {
    nodesQuery: UseQueryResult<void | ListNodesResponse, Error>;
    plugins: VervPlugin[];
}

function NodeList({nodesQuery, plugins}: NodeListProps) {
    function handleShell() {
        alert('shell is not available yet');
    }

    function handleDrain() {
        alert('drain is not available yet');
    }

    if (nodesQuery.isLoading) {
        return (
            <div className={cls.skeletonList}>
                <SkeletonNodeCard/>
                <SkeletonNodeCard/>
                <SkeletonNodeCard/>
            </div>
        );
    }

    return (
        <NodesPanel
            nodes={nodesQuery.data?.nodes || []}
            plugins={plugins}
            onShell={handleShell}
            onDrain={handleDrain}
        />
    );
}

interface PluginsListProps {
    plugins: MatrixPlugin[];
    nodesQuery: UseQueryResult<void | ListNodesResponse, Error>;
}

function PluginsList({plugins, nodesQuery}: PluginsListProps) {

    function handleDisable(pluginName: string, nodeId: string) {
        alert(`not implemented: disable ${pluginName} on ${nodeId}`);
    }

    return (
        <PluginMatrix
            nodes={nodesQuery.data?.nodes || []}
            plugins={plugins}
            onDisable={handleDisable}/>
    )
}

