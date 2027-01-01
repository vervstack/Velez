import {afterEach, describe, expect, it, vi} from 'vitest';
import {fireEvent, render, screen} from '@testing-library/react';

import PluginMatrix, {type MatrixPlugin} from '@/widgets/controlplane/PluginMatrix';
import {NodeBaseInfo, VervPluginState, VervPluginType} from '@/app/api/velez';
import {VervPlugin} from '@/model/services/VervPlugins.tsx';
import {useDialog} from '@/app/hooks/dialog/Dialog.tsx';
import PluginManageDialog from '@/dialogs/PluginManageDialog/PluginManageDialog.tsx';

const navigateMock = vi.hoisted(() => vi.fn());

vi.mock('react-router-dom', () => ({
    useNavigate: () => navigateMock,
}));

function buildPlugin(type: MatrixPlugin['type'], serviceName: string, state: VervPluginState): MatrixPlugin {
    const plugin = new VervPlugin(type, serviceName);
    return {...plugin, type, state};
}

const nodes: NodeBaseInfo[] = [{id: 'node-1', name: 'node-1'}];

describe('PluginMatrix', () => {
    afterEach(() => {
        useDialog.setState({children: null});
        navigateMock.mockReset();
    });

    it('renders rows sorted by status rank: running, then warning/dead, then disabled/unknown', () => {
        const disabledPlugin = buildPlugin(VervPluginType.matreshka, 'matreshka', VervPluginState.disabled);
        const runningPlugin = buildPlugin(VervPluginType.makosh, 'makosh', VervPluginState.running);
        const warningPlugin = buildPlugin(VervPluginType.portainer, 'portainer', VervPluginState.warning);

        render(
            <PluginMatrix
                nodes={nodes}
                plugins={[disabledPlugin, runningPlugin, warningPlugin]}
            />,
        );

        const titles = screen.getAllByText(/^(Matreshka|Makosh|Portainer)$/).map(el => el.textContent);

        expect(titles).toEqual(['Makosh', 'Portainer', 'Matreshka']);
    });

    it('does not throw when mounting with the FLIP ref/layout-effect code in jsdom', () => {
        const plugin = buildPlugin(VervPluginType.matreshka, 'matreshka', VervPluginState.running);

        expect(() => render(<PluginMatrix nodes={nodes} plugins={[plugin]}/>)).not.toThrow();
    });

    it('renders friendly Grafana label for a backend-reported grafana plugin row', () => {
        const grafana = buildPlugin(VervPluginType.grafana, '', VervPluginState.disabled);
        render(<PluginMatrix nodes={nodes} plugins={[grafana]}/>);
        expect(screen.getByText('Grafana')).toBeTruthy();
    });

    it('opens PluginManageDialog for disabled grafana via Manage without EnablePlugin or empty navigation', () => {
        const grafana = buildPlugin(VervPluginType.grafana, '', VervPluginState.disabled);
        render(<PluginMatrix nodes={nodes} plugins={[grafana]}/>);

        fireEvent.click(screen.getByText('Grafana'));
        expect(navigateMock).not.toHaveBeenCalled();

        fireEvent.click(screen.getByRole('button', {name: 'Manage'}));
        const children = useDialog.getState().children;
        expect(children).toHaveLength(1);
        const child = children?.[0];
        expect(child?.type).toBe(PluginManageDialog);
        expect(child?.props.pluginType).toBe(VervPluginType.grafana);
    });

    it('shows Manage (not Open service) for running grafana and opens manage dialog', () => {
        const grafana = buildPlugin(VervPluginType.grafana, 'grafana_main', VervPluginState.running);
        render(<PluginMatrix nodes={nodes} plugins={[grafana]}/>);

        expect(screen.queryByRole('button', {name: 'Open service'})).toBeNull();
        fireEvent.click(screen.getByRole('button', {name: 'Manage'}));
        expect(useDialog.getState().children?.[0]?.props.pluginType).toBe(VervPluginType.grafana);
        expect(navigateMock).not.toHaveBeenCalled();
    });
});
