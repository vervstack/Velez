import {ReactNode} from "react";

function Icon({children}: {children: ReactNode}) {
    return <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.3" strokeLinecap="round" strokeLinejoin="round" aria-hidden="true">{children}</svg>;
}

export function OverviewIcon() {
    return <Icon><rect x="2" y="2" width="5" height="5"/><rect x="9" y="2" width="5" height="5"/><rect x="2" y="9" width="5" height="5"/><rect x="9" y="9" width="5" height="5"/></Icon>;
}

export function UsersIcon() {
    return <Icon><circle cx="8" cy="5" r="3"/><path d="M2 14c0-3 2-5 6-5s6 2 6 5"/></Icon>;
}

export function PeersIcon() {
    return <Icon><rect x="2" y="2" width="10" height="8" rx="1"/><path d="M5 13h4m-2-3v3"/><rect x="11" y="7" width="3" height="7" rx="1"/></Icon>;
}

export function ApiKeysIcon() {
    return <Icon><circle cx="5" cy="5" r="3"/><path d="m7 7 6 6m-2-2 2-2"/><circle cx="5" cy="5" r=".5"/></Icon>;
}

export function RoutesIcon() {
    return <Icon><path d="M2 4h8l-2-2m2 2L8 6M14 12H6l2-2m-2 2 2 2"/></Icon>;
}

export function PreauthKeysIcon() {
    return <Icon><path d="M2 4h12v3a1 1 0 0 0 0 2v3H2V9a1 1 0 0 0 0-2zM9 4v8"/></Icon>;
}

export function AclIcon() {
    return <Icon><path d="M8 1 14 3v4c0 4-2 6-6 8-4-2-6-4-6-8V3z"/></Icon>;
}

export function CertificateIcon() {
    return <Icon><path d="M8 1 14 3v4c0 4-2 6-6 8-4-2-6-4-6-8V3z"/><path d="m5.5 7.5 1.7 1.7 3.3-3.4"/></Icon>;
}

export function PortExposureIcon() {
    return <Icon><rect x="2" y="5" width="5" height="6" rx="1"/><rect x="9" y="5" width="5" height="6" rx="1"/><path d="M4.5 2v3m7-3v3m-7 6v3m7-3v3"/></Icon>;
}

