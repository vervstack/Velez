import {useMemo} from 'react';
import {UseQueryResult} from '@tanstack/react-query';
import {AnimatePresence, motion} from 'framer-motion';

import cls from '@/pages/controlplane/ControlPlanePage.module.css';

import {ListNodesResponse, NodeStatus, VervPluginType} from "@/app/api/velez";

import StatCard, {Level} from '@/components/base/StatCard';
import Button from '@/components/base/Button';
import NodesPanel from '@/widgets/controlplane/NodesPanel';
import PluginMatrix, {type MatrixPlugin} from '@/widgets/controlplane/PluginMatrix';
import SkeletonNodeCard from '@/components/node/SkeletonNodeCard';

import {IsStatefullModeEnabled, ListNodesQuery, ListPluginsQuery, NodeHardwareQuery} from '@/processes/queries/control_plane';
import {useDialog} from '@/app/hooks/dialog/Dialog';
import SelfRedeployDialog from '@/dialogs/SelfRedeployDialog/SelfRedeployDialog';
import {openStatefullPgDialog} from '@/dialogs/PluginManageDialog/plugins/openStatefullPgDialog';
import {VervPlugin} from '@/model/services/VervPlugins';

function isControlPlanePlugin(plugin: VervPlugin): plugin is MatrixPlugin {
    return plugin.type !== VervPluginType.headscale;
}

export default function ControlPlanePage() {

    const nodesQuery = ListNodesQuery();

    const pluginsQuery = ListPluginsQuery();
    const plugins = useMemo(() => (pluginsQuery.data || []).filter(isControlPlanePlugin), [pluginsQuery.data]);

    NodeHardwareQuery();

    const isClusterMode = IsStatefullModeEnabled();

    const {OpenDialog} = useDialog();

    function handleSelfRedeploy() {
        OpenDialog(<SelfRedeployDialog/>);
    }

    function handleSetupCluster() {
        const plugin = pluginsQuery.data?.find(p => p.type === VervPluginType.statefull_pg)
            ?? new VervPlugin(VervPluginType.statefull_pg, '');
        void openStatefullPgDialog(plugin);
    }

    return (
        <div className={cls.ControlPlanePageContainer}>
            <StatsGrid
                nodesQuery={nodesQuery}
                isClusterMode={isClusterMode}
                onSetupCluster={handleSetupCluster}/>

            <NodeList
                nodesQuery={nodesQuery}
                plugins={plugins}
                onRedeploy={handleSelfRedeploy}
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
    isClusterMode: boolean;
    onSetupCluster: () => void;
}

function StatsGrid({nodesQuery, isClusterMode, onSetupCluster}: StatsGridProps) {
    const nodes = nodesQuery.data?.nodes || [];

    const onlineCount = nodes
        .filter(n => n.status === NodeStatus.NodeStatus_Online).length;
    const degradedCount = nodes
        .filter(n => n.status === NodeStatus.NodeStatus_Degraded).length;

    const offlineCount = nodes
        .filter(n => n.status === NodeStatus.NodeStatus_Offline).length;
    return (
        <div className={cls.StatsWrapper}>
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
            <AnimatePresence initial={false}>
                {!isClusterMode && (
                    <motion.div
                        key="cluster-stats-lock"
                        className={cls.StatsLockOverlay}
                        initial={{opacity: 0}}
                        animate={{opacity: 1}}
                        exit={{opacity: 0}}
                        transition={{duration: 0.22, ease: 'easeOut'}}
                    >
                        <svg className={cls.StatsLockIcon} viewBox="0 0 24 24" fill="none"
                             stroke="currentColor" strokeWidth="1.6" strokeLinecap="round" strokeLinejoin="round"
                             aria-hidden="true">
                            <rect x="4" y="11" width="16" height="10" rx="2"/>
                            <path d="M8 11V7a4 4 0 0 1 8 0v4"/>
                        </svg>
                        <span className={cls.StatsLockHint}>Cluster statistics</span>
                        <Button variant="primary" onClick={onSetupCluster}>Setup cluster</Button>
                    </motion.div>
                )}
            </AnimatePresence>
        </div>
    )
}

interface NodeListProps {
    nodesQuery: UseQueryResult<void | ListNodesResponse, Error>;
    plugins: VervPlugin[];
    onRedeploy: () => void;
}

function NodeList({nodesQuery, plugins, onRedeploy}: NodeListProps) {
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
            onRedeploy={onRedeploy}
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
