import {Checkbox} from '@vervstack/chures';

import PortInput from '@/components/base/PortInput.tsx';
import {StatefullPgContext} from '@/dialogs/PluginManageDialog/plugins/StatefullPgContext.ts';
import cls from '@/dialogs/PluginManageDialog/PluginManageDialog.module.css';

interface StatefullPgSettingsScreenProps
    extends Pick<StatefullPgContext, 'exposePort' | 'portNumber' | 'isRunningInContainer'> {
    updateContext(partial: Partial<StatefullPgContext>): void;
}

export default function StatefullPgSettingsScreen(
    {exposePort, portNumber, isRunningInContainer, updateContext}: StatefullPgSettingsScreenProps) {

    function handlePortChange(port: number | null) {
        updateContext({portNumber: port === null ? "" : String(port), isPortValid: port === null});
    }

    function handleValidityChange(isPortValid: boolean) {
        updateContext({isPortValid});
    }

    function handleExposePortChange(isChecked: boolean) {
        updateContext({exposePort: isChecked});
    }

    return (
        <div className={cls.ActionSection}>
            {!isRunningInContainer && (
                <div className={cls.WarnHint}>
                    <span className={cls.WarnHintIcon}>💡</span>
                    <span>Velez is running as a binary on this node, so the port must stay exposed.</span>
                </div>
            )}
            <Checkbox
                label="Expose port"
                checked={exposePort}
                disabled={!isRunningInContainer}
                onChange={handleExposePortChange}
            />

            {exposePort && (
                <div className={cls.InputGroup}>
                    <PortInput label="Port number" value={portNumber === "" ? null : Number(portNumber)}
                        onChange={handlePortChange} onValidityChange={handleValidityChange}/>
                </div>
            )}
        </div>
    );
}
