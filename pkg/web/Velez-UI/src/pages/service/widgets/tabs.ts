import {ComponentType} from "react";
import {OverviewIcon, MetricsIcon, AccessIcon, UsersIcon, PeersIcon, ApiKeysIcon, RoutesIcon, PreauthKeysIcon, AclIcon} from "./tabIcons.tsx";

export type ServiceTab = 'overview' | 'metrics' | 'access' | 'users' | 'peers' | 'api-keys' | 'routes' | 'preauth-keys' | 'acl';

export interface TabInfo {
    id: ServiceTab;
    label: string;
    icon: ComponentType;
}

export const TABS: TabInfo[] = [
    {id: 'overview', label: 'Overview', icon: OverviewIcon},
    {id: 'metrics', label: 'Metrics', icon: MetricsIcon},
    {id: 'access', label: 'Access', icon: AccessIcon},
];

export const VCN_TABS: TabInfo[] = [
    ...TABS,
    {id: 'users', label: 'Users', icon: UsersIcon},
    {id: 'peers', label: 'Peers', icon: PeersIcon},
    {id: 'api-keys', label: 'API keys', icon: ApiKeysIcon},
    {id: 'routes', label: 'Routes', icon: RoutesIcon},
    {id: 'preauth-keys', label: 'Preauth keys', icon: PreauthKeysIcon},
    {id: 'acl', label: 'ACL', icon: AclIcon},
];
