import {describe, expect, it, vi} from 'vitest';
import {fireEvent, render, screen} from '@testing-library/react';
import {QueryClient, QueryClientProvider} from '@tanstack/react-query';
import {createElement, ReactNode} from 'react';

import Sidebar from '@/widgets/sidebar/Sidebar';

vi.mock('@/widgets/sidebar/SidebarVersion', () => ({default: () => null}));

function createWrapper() {
    const queryClient = new QueryClient({defaultOptions: {queries: {retry: false}}});

    return function Wrapper({children}: { children: ReactNode }) {
        return createElement(QueryClientProvider, {client: queryClient}, children);
    };
}

describe('Sidebar', () => {
    it('renders navigation items', () => {
        const Wrapper = createWrapper();

        render(
            createElement(Wrapper, null, createElement(Sidebar, {
                activeNav: 'controlplane',
                onNavChange: vi.fn(),
            })),
        );

        expect(screen.getByText('Control Plane')).toBeInTheDocument();
        expect(screen.getByText('Containers')).toBeInTheDocument();
        expect(screen.queryByText('Deployments')).not.toBeInTheDocument();
    });
    it("filters all navigation items and expands the remainder", () => {
        const Wrapper = createWrapper();
        render(createElement(Wrapper, null, createElement(Sidebar, {activeNav: 'services', onNavChange: vi.fn()})));
        expect(screen.getByText('Transfer').closest('[aria-hidden]')).toHaveAttribute('aria-hidden', 'true');
        fireEvent.click(screen.getByRole('button', {name: /Show more/}));
        expect(screen.getByText('Transfer').closest('[aria-hidden]')).toHaveAttribute('aria-hidden', 'false');
        fireEvent.click(screen.getByRole('button', {name: /Show less/}));
        fireEvent.change(screen.getByRole('textbox', {name: 'Search services'}), {target: {value: 'WEBSERVERS'}});
        expect(screen.getByText('WebServers')).toBeInTheDocument();
        expect(screen.queryByText('Transfer')).not.toBeInTheDocument();
        expect(screen.queryByRole('button', {name: /Show more/})).not.toBeInTheDocument();
    });

    it("marks the active service type current and reveals it from the collapsed section", () => {
        const Wrapper = createWrapper();
        render(createElement(Wrapper, null, createElement(Sidebar, {activeNav: 'dinds', onNavChange: vi.fn()})));
        const dindItem = screen.getByText('Docker daemons').closest('div');
        const servicesItem = screen.getByText('Services', {selector: 'span'}).closest('div');
        expect(dindItem).toHaveAttribute('aria-current', 'page');
        expect(dindItem?.parentElement?.parentElement).toHaveAttribute('aria-hidden', 'false');
        expect(servicesItem).not.toHaveAttribute('aria-current');
    });
});
