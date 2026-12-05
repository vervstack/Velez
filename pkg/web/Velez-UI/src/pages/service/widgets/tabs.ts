export type ServiceTab = 'overview' | 'metrics' | 'instances' | 'history' | 'access' | 'users' | 'peers' | 'api-keys' | 'routes' | 'preauth-keys' | 'acl';

export interface TabInfo {
    id: ServiceTab;
    label: string;
}

export const TABS: TabInfo[] = [
    {id: 'overview', label: 'Overview'},
    {id: 'metrics', label: 'Metrics'},
    {id: 'instances', label: 'Instances'},
    {id: 'history', label: 'History'},
    {id: 'access', label: 'Access'},
];

export const VCN_TABS: TabInfo[] = [
    {id: 'overview', label: 'Overview'},
    {id: 'metrics', label: 'Metrics'},
    {id: 'instances', label: 'Instances'},
    {id: 'history', label: 'History'},
    {id: 'access', label: 'Access'},
    {id: 'users', label: 'Users'},
    {id: 'peers', label: 'Peers'},
    {id: 'api-keys', label: 'API keys'},
    {id: 'routes', label: 'Routes'},
    {id: 'preauth-keys', label: 'Preauth keys'},
    {id: 'acl', label: 'ACL'},
];
