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

    return (
        <ServiceDetailLayout
            serviceName={key}
            headerActions={<ServiceLifecycleActions serviceName={key}/>}
            extraContent={<WebServerConfigs serviceName={key}/>}
        />
    );
}
