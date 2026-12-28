import {ComponentType} from "react";

import {OverviewIcon, UsersIcon, PeersIcon, ApiKeysIcon, RoutesIcon, AclIcon}
    from "@/pages/service/widgets/tabIcons.tsx";

export type ServiceTab = 'overview' | 'users' | 'peers' | 'api-keys' | 'routes' | 'acl'
    | 'containers' | 'certificate' | 'ports';

export interface TabInfo {
    id: ServiceTab;
    label: string;
    icon: ComponentType;
}

export const TABS: TabInfo[] = [
    {id: 'overview', label: 'Overview', icon: OverviewIcon},
];

export const VCN_TABS: TabInfo[] = [
    ...TABS,
    {id: 'users', label: 'Users', icon: UsersIcon},
    {id: 'peers', label: 'Peers', icon: PeersIcon},
    {id: 'routes', label: 'Routes', icon: RoutesIcon},
    {id: 'acl', label: 'ACL', icon: AclIcon},
    {id: 'api-keys', label: 'API keys', icon: ApiKeysIcon},
];
