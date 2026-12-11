import {VervPluginState} from '@/app/api/velez';
import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";
import {useToaster} from "@/app/hooks/toaster/Toaster.ts";
import {queryClient} from "@/app/queryClient.ts";
import {hardwareQueryOptions} from "@/processes/queries/control_plane.ts";
import {VervPlugin} from "@/model/services/VervPlugins.tsx";
import {OpenWizardDialog} from "@/dialogs/StepsDialog/openWizardDialog.tsx";
import {StatefullPgContext} from "@/dialogs/PluginManageDialog/plugins/StatefullPgContext.ts";
import StatefullPgDeadPrompt from "@/dialogs/PluginManageDialog/plugins/StatefullPgDeadPrompt.tsx";
import StatefullPgOverviewScreen
    from "@/dialogs/PluginManageDialog/plugins/screens/StatefullPgOverviewScreen.tsx";
import StatefullPgSettingsScreen
    from "@/dialogs/PluginManageDialog/plugins/screens/StatefullPgSettingsScreen.tsx";
import StatefullPgReviewScreen
    from "@/dialogs/PluginManageDialog/plugins/screens/StatefullPgReviewScreen.tsx";
import StatefullPgProgressScreen
    from "@/dialogs/PluginManageDialog/plugins/screens/StatefullPgProgressScreen.tsx";

export function openStatefullPgDialog(plugin: VervPlugin): Promise<void> {
    if (plugin.state == VervPluginState.dead) {
        useDialog.getState().OpenDialog(<StatefullPgDeadPrompt plugin={plugin}/>);
        return Promise.resolve();
    }

    const steps = [
        {name: 'overview', label: 'Overview', component: StatefullPgOverviewScreen},
        {name: 'settings', label: 'Settings', component: StatefullPgSettingsScreen,
            canProceed: (context: StatefullPgContext) => !context.exposePort || context.isPortValid === true},
        {name: 'review', label: 'Review', component: StatefullPgReviewScreen},
    ];
    const header = {icon: '⛁', eyebrow: 'Plugins', eyebrowDetail: 'statefull-pg'};

    const resolveContext: Promise<Partial<StatefullPgContext>> = queryClient.fetchQuery(hardwareQueryOptions())
        .then((res) => {
            const isRunningInContainer = !!res.isRunningInContainer;
            return {isRunningInContainer, exposePort: !isRunningInContainer};
        });

    resolveContext.catch(useToaster.getState().catchGrpc);

    OpenWizardDialog<StatefullPgContext>({
        steps,
        initialContext: {exposePort: false, portNumber: '5432', isRunningInContainer: true},
        header,
        loadingHint: "Loading this node's hardware to configure cluster mode…",
        resolveContext,
        finalStep: StatefullPgProgressScreen,
    });

    return resolveContext.then(() => undefined, () => undefined);
}
