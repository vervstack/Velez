import {useLayoutEffect, useRef} from 'react';
import {useNavigate} from 'react-router-dom';

import {NodeBaseInfo, VervPluginState, VervPluginType} from "@/app/api/velez";
import {VervPlugin} from "@/model/services/VervPlugins.tsx";

import cls from '@/widgets/controlplane/PluginMatrix.module.css';

import SectionLabel from '@/components/base/SectionLabel';
import StatusDot from '@/components/base/StatusDot';
import IconButton from '@/components/base/IconButton';
import PluginManageDialog, {type ManageablePluginType} from '@/dialogs/PluginManageDialog/PluginManageDialog';
import {openStatefullPgDialog} from '@/dialogs/PluginManageDialog/plugins/openStatefullPgDialog.tsx';
import {Routes} from '@/app/router/Routes';
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";


export type MatrixPlugin = VervPlugin & {type: ManageablePluginType};

interface PluginMatrixProps {
    nodes: NodeBaseInfo[];
    plugins: MatrixPlugin[];
    onEnable?: (pluginType: VervPluginType, payload?: never) => Promise<void>;
    onDisable?: (pluginName: string, nodeId: string) => void;
}

export default function PluginMatrix(props: PluginMatrixProps) {
    return (
        <div className={cls.PluginMatrixContainer}>
            <div className={cls.Header}>
                <SectionLabel>VervStack Plugins</SectionLabel>
            </div>

            <Table {...props}/>
        </div>
    );
}

interface TableProps extends PluginMatrixProps {
}

function getStatusRank(state?: VervPluginState): number {
    switch (state) {
        case VervPluginState.running:
            return 0;
        case VervPluginState.warning:
        case VervPluginState.dead:
            return 1;
        default:
            return 2;
    }
}

function sortPluginsByStatus(plugins: MatrixPlugin[]): MatrixPlugin[] {
    return [...plugins].sort((a, b) => getStatusRank(a.state) - getStatusRank(b.state));
}

// registry is superseded by the dedicated Container Registry page — the backend may still
// report it in ListPlugins until its plugin call sites are removed, but it has no metaByType
// entry any more, so it must not render as a row here.
function excludeRetiredPlugins(plugins: MatrixPlugin[]): MatrixPlugin[] {
    return plugins.filter((p) => p.type !== VervPluginType.registry);
}

function pluginDisplayTitle(plugin: MatrixPlugin): string {
    return plugin.type === VervPluginType.grafana ? "Grafana" : plugin.title;
}

function Table({nodes, plugins}: TableProps) {

    const colTemplate = `180px repeat(${nodes.length}, 1fr) 80px`;
    const sortedPlugins = sortPluginsByStatus(excludeRetiredPlugins(plugins));
    const orderKey = sortedPlugins.map(v => v.type).join('|');

    const rowNodes = useRef(new Map<string, HTMLDivElement>());
    const prevRects = useRef(new Map<string, DOMRect>());

    function setRowRef(key: string, node: HTMLDivElement | null) {
        if (node) {
            rowNodes.current.set(key, node);
        } else {
            rowNodes.current.delete(key);
        }
    }

    useLayoutEffect(() => {
        const nextRects = new Map<string, DOMRect>();

        rowNodes.current.forEach((node, key) => {
            const newRect = node.getBoundingClientRect();
            nextRects.set(key, newRect);

            const oldRect = prevRects.current.get(key);
            if (!oldRect) {
                return;
            }

            const deltaY = oldRect.top - newRect.top;
            if (!deltaY) {
                return;
            }

            node.style.transition = 'none';
            node.style.transform = `translateY(${deltaY}px)`;

            requestAnimationFrame(() => {
                node.style.transition = 'transform 200ms ease';
                node.style.transform = 'none';
            });
        });

        prevRects.current = nextRects;
    }, [orderKey]);

    return (
        <div className={cls.TableContainer}>
            <div className={cls.TableHeader}
                 style={{gridTemplateColumns: colTemplate}}>

                <span className={cls.HeaderCell}>Plugin</span>

                {nodes.map(NodeHeader)}

                <span className={cls.HeaderCell}></span>
            </div>

            {sortedPlugins.map(v => (
                <div key={v.type} className={cls.RowWrapper} ref={node => setRowRef(v.type, node)}>
                    <PluginContent plugin={v} colTemplate={colTemplate}/>
                </div>
            ))}
        </div>
    )
}


function NodeHeader(n: NodeBaseInfo) {
    return (
        <span key={n.id} className={cls.HeaderCellCenter}>
            Status
        </span>)
        ;
}


interface PluginContentProps {
    plugin: MatrixPlugin;
    colTemplate: string;
}

function PluginContent({plugin, colTemplate}: PluginContentProps) {
    const navigate = useNavigate();
    const {OpenDialog} = useDialog();

    const isDisabled = plugin.state === VervPluginState.disabled;
    // auto_update runs inside Velez itself: no service page to open, and it cannot be enabled via EnablePlugin
    const isInProcess = plugin.type === VervPluginType.auto_update;
    const isGrafana = plugin.type === VervPluginType.grafana;
    const isNameClickable = !isDisabled && !isInProcess && Boolean(plugin.serviceName);

    function handleManagePlugin() {
        if (plugin.type == VervPluginType.auto_update) {
            navigate(Routes.AutoUpdate);
            return;
        }
        if (plugin.type == VervPluginType.statefull_pg) {
            openStatefullPgDialog(plugin);
            return;
        }
        OpenDialog(<PluginManageDialog pluginType={plugin.type}/>)
    }


    function openServicePage(serviceName: string) {
        if (!serviceName) return;
        navigate(`${Routes.Service}/${serviceName}`);
    }

    return (
        <div
            className={cls.TableRow}
            style={{
                gridTemplateColumns: colTemplate,
            }}
        >
            <div
                className={`${cls.PluginCell} ${isNameClickable ? cls.PluginCellClickable : ''}`}
                onClick={isNameClickable ? () => openServicePage(plugin.serviceName) : undefined}
            >
                <span className={cls.pluginName}>{pluginDisplayTitle(plugin)}</span>
            </div>

            <div className={cls.statusCell}>
                <StatusDot
                    status={mapVervPluginStateToPluginStatus(plugin.state)}/>
            </div>

            <div className={cls.manageCell}>
                {
                    plugin.state == VervPluginState.running && !isInProcess && !isGrafana ?
                        <IconButton
                            label={"Open service"}
                            onClick={() => openServicePage(plugin.serviceName)}
                        />
                        :
                        <IconButton
                            label="Manage"
                            onClick={handleManagePlugin}
                            title="Manage plugin"
                        />
                }
            </div>
        </div>)
}

function mapVervPluginStateToPluginStatus(state?: VervPluginState): 'running' | 'degraded' | 'stopped' | 'online' | 'offline' | 'enabled' | 'disabled' {
    switch (state) {
        case VervPluginState.running:
            return 'enabled';
        case VervPluginState.disabled:
            return 'disabled';
        case VervPluginState.warning:
        case VervPluginState.dead:
            return 'degraded';
        default:
            return 'disabled';
    }
}
