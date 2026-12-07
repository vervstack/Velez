import {useDialog} from "@/app/hooks/dialog/Dialog.tsx";
import {useEnvironmentStore} from "@/app/hooks/environment/Environment.ts";
import Button from "@/components/base/Button.tsx";
import AcmeCertsDialog from "@/dialogs/AcmeCertsDialog/AcmeCertsDialog.tsx";
import {useParams} from "react-router-dom";

import ServiceDetailLayout from "@/pages/service/widgets/ServiceDetailLayout.tsx";
import ServiceLifecycleActions from "@/pages/service/widgets/ServiceLifecycleActions.tsx";
import WebServerConfigs from "@/pages/service/widgets/WebServerConfigs.tsx";

// WebServerServicePage is the detail view for a WebServer (nginx) service —
// the shared ServiceDetailLayout with the generic lifecycle actions (which
// already include Reload for WebServers) plus the live config editor.

export default function WebServerServicePage() {
    const params = useParams<Record<string, string>>();
    const key = params["key"] || "";
    const environment = useEnvironmentStore(state => state.selectedEnvironment);
    const {OpenDialog} = useDialog();

    function openAcmeCerts() {
        OpenDialog(<AcmeCertsDialog serviceName={key} environment={environment}/>);
    }

    return (
        <ServiceDetailLayout
            serviceName={key}
            headerActions={<><Button onClick={openAcmeCerts} disabled={!environment}>Certs (ACME)</Button><ServiceLifecycleActions serviceName={key}/></>}
            extraContent={<WebServerConfigs serviceName={key}/>}
        />
    );
}
