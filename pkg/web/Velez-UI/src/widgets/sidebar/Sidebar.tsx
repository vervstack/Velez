import cn from 'classnames';
import {ReactNode, useEffect, useMemo, useState} from 'react';
import {Input} from '@vervstack/chures';

import cls from '@/widgets/sidebar/Sidebar.module.css';
import SectionLabel from '@/components/base/SectionLabel';
import SidebarVersion from '@/widgets/sidebar/SidebarVersion';
import VelezIcon from '@/assets/icons/services/velez.svg';
import S3Icon from '@/components/base/icons/S3Icon';
import ClickhouseIcon from '@/components/base/icons/ClickhouseIcon.tsx';
import RedisIcon from '@/components/base/icons/RedisIcon';


export type NavId = 'controlplane' | 'vcn' | 'networks' | 'containers' | 'services' | 'postgres' | 'registries' | 'runners' | 'dinds' | 's3' | 'dms' | 'couchdb' | 'clickhouse' | 'redis' | 'haproxy' | 'webservers' | 'transfer' | 'grafana' | 'loki' | 'victoriametrics' | 'tempo';
type ToolId = 'secrets' | 'config' | 'logs' | 'settings' | 'auth';

interface SidebarProps {
    activeNav: NavId;
    onNavChange: (id: NavId) => void;
    onToolNav?: (id: ToolId) => void;
}

import GrafanaIcon from '@/components/base/icons/GrafanaIcon.tsx';
import LokiIcon from '@/components/base/icons/LokiIcon.tsx';
import VictoriaMetricsIcon from '@/components/base/icons/VictoriaMetricsIcon.tsx';
import TempoIcon from '@/components/base/icons/TempoIcon.tsx';
const VELEZ_ITEMS: Array<{ id: NavId; label: string; icon: ReactNode }> = [
    {id: 'controlplane', label: 'Control Plane', icon: '⬡'},
    {id: 'networks', label: 'Networks', icon: '⇄'},
    {id: 'containers', label: 'Containers', icon: '⬕'},
];

const NAV_ITEMS: typeof VELEZ_ITEMS = [
    {id: 'services', label: 'Services', icon: '⬡'},
    {id: 'vcn', label: 'VCN', icon: '◎'},
    {id: 'couchdb', label: 'CouchDB', icon: '⛁'},
    {id: 'clickhouse', label: 'ClickHouse', icon: <ClickhouseIcon className={cls.navSvgIcon}/>},
    {id: 'redis', label: 'Redis', icon: <RedisIcon className={cls.navSvgIcon}/>},
    {id: 'postgres', label: 'Postgres', icon: '⛁'},
    {id: 'dms', label: 'DMS', icon: '◎'},
    {id: 's3', label: 'S3 storage', icon: <S3Icon className={cls.navSvgIcon}/>},
    {id: 'webservers', label: 'WebServers', icon: '⛨'},
    {id: 'haproxy', label: 'HAProxy', icon: '⇉'},
    {id: 'dinds', label: 'Docker daemons', icon: '▤'},
    {id: 'runners', label: 'Runners', icon: '⚙'},
    {id: 'registries', label: 'Registries', icon: '▣'},
    {id: 'transfer', label: 'Transfer', icon: '⇆'},
    {id: 'grafana', label: 'Grafana', icon: <GrafanaIcon className={cls.navSvgIcon}/>},
    {id: 'loki', label: 'Loki', icon: <LokiIcon className={cls.navSvgIcon}/>},
    {id: 'victoriametrics', label: 'VictoriaMetrics', icon: <VictoriaMetricsIcon className={cls.navSvgIcon}/>},
    {id: 'tempo', label: 'Tempo', icon: <TempoIcon className={cls.navSvgIcon}/>},
];

const TOOL_ITEMS = [
    {id: 'secrets', label: 'Secrets', icon: '⊡'},
    {id: 'config', label: 'Config', icon: '≡'},
    {id: 'logs', label: 'Logs', icon: '≈'},
    {id: 'auth', label: 'Auth', icon: '⚿'},
    {id: 'settings', label: 'Settings', icon: '◈'},
];

export default function Sidebar({activeNav, onNavChange, onToolNav}: SidebarProps) {
    const [search, setSearch] = useState("");
    const [isExpanded, setIsExpanded] = useState(false);
    const filteredItems = useMemo(() => NAV_ITEMS.filter((item) =>
        item.label.toLowerCase().includes(search.trim().toLowerCase())), [search]);
    const isFiltering = search.trim().length > 0;
    const firstItems = isFiltering ? filteredItems : filteredItems.slice(0, 7);
    const remainingItems = isFiltering ? [] : filteredItems.slice(7);
    const activeInRemainder = remainingItems.some((item) => item.id === activeNav);

    useEffect(() => {
        if (!isFiltering && activeInRemainder) {
            setIsExpanded(true);
        }
    }, [activeInRemainder, isFiltering]);

    function renderNavItem(n: typeof NAV_ITEMS[number]) {
        return <NavItem key={n.id} id={n.id} label={n.label} icon={n.icon}
                        isActive={activeNav === n.id} onNavChange={onNavChange}/>;
    }

    return (
        <aside className={cls.SidebarContainer}>
            <Logo/>

            {/* Main nav */}
            <nav className={cls.nav}>
                <div className={cn(cls.sectionHeader, cls.navSectionHeader)}>
                    <SectionLabel>Velez</SectionLabel>
                </div>
                {VELEZ_ITEMS.map(renderNavItem)}
                <div className={cls.divider}/>
                <div className={cn(cls.sectionHeader, cls.navSectionHeader)}>
                    <SectionLabel>Services</SectionLabel>
                </div>
                <div className={cls.Search}>
                    <span aria-hidden="true">⌕</span>
                    <Input aria-label="Search services" placeholder="Search services" value={search} setValue={setSearch}/>
                </div>
                {firstItems.map(renderNavItem)}
                <div className={cn(cls.Collapse, {[cls.CollapseOpen]: isExpanded && !isFiltering})}
                     aria-hidden={!isExpanded || isFiltering}>
                    <div className={cls.CollapseInner}>{remainingItems.map(renderNavItem)}</div>
                </div>
                {remainingItems.length > 0 && <button type="button" className={cls.Toggle} onClick={() => setIsExpanded(!isExpanded)}>
                    {isExpanded ? "Show less" : `Show more (${remainingItems.length})`}
                </button>}

                <div className={cls.divider}/>
                <div className={cn(cls.sectionHeader, cls.navSectionHeader)}>
                    <SectionLabel>Tools</SectionLabel>
                </div>

                {TOOL_ITEMS.map(function renderToolItem(item) {
                    function handleToolClick() {
                        if (onToolNav) {
                            onToolNav(item.id as ToolId);
                        }
                    }

                    return (
                        <div
                            key={item.id}
                            className={cls.toolItem}
                            onClick={handleToolClick}
                        >
                            <span className={cls.toolIcon}>{item.icon}</span>
                            <span className={cls.toolLabel}>{item.label}</span>
                        </div>
                    );
                })}
            </nav>

            <UserBar/>
            <SidebarVersion/>
        </aside>
    );
}


function Logo() {
    return (
        <div className={cls.LogoContainer}>
            <img src={VelezIcon} alt="Velez" className={cls.logoIcon}/>
            <span className={cls.logoText}>
                Velez
                <span className={cls.logoSub}> / VervStack</span>
            </span>
        </div>
    )
}

interface NavItemProps {
    id: NavId;
    label: string;
    icon: ReactNode;
    isActive: boolean;
    onNavChange: (id: NavId) => void;
}

function NavItem({isActive, onNavChange, id, label, icon}: NavItemProps) {
    function handleClick() {
        onNavChange(id);
    }

    return (
        <div
            key={id}
            className={cn(cls.navItem, {[cls.navItemActive]: isActive})}
            aria-current={isActive ? 'page' : undefined}
            onClick={handleClick}
        >
            <span className={cls.navIcon}>{icon}</span>
            <span className={cn(cls.navLabel, {[cls.navLabelActive]: isActive})}>
                {label}
            </span>
        </div>
    );
}

function UserBar() {
    return (
        <div className={cls.UserBarContainer}>
            <div className={cls.Avatar}>RS</div>

            <div>
                <div className={cls.UserName}>RedSock</div>
                <div className={cls.UserRole}>admin</div>
            </div>
        </div>)
}
