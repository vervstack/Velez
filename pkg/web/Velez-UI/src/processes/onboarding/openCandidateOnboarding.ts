import type {DockerContainer, OnboardingCandidate} from "@/app/api/velez"
import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import {openOnboardCouchdbInstanceDialog} from "@/dialogs/OnboardCouchdbInstanceDialog/OnboardCouchdbInstanceDialog.tsx"
import {openOnboardS3InstanceDialog} from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.tsx"
import {openOnboardVcnNetworkDialog} from "@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.tsx"

export function openCandidateOnboardingDialog(candidate: OnboardingCandidate, container?: DockerContainer): void {
    switch (candidate.serviceType) {
        case "couchdb":
            openOnboardCouchdbInstanceDialog(candidate)
            break
        case "s3":
            openOnboardS3InstanceDialog(candidate)
            break
        case "headscale":
            openOnboardVcnNetworkDialog(candidate)
            break
        case "webserver":
            openWebServerOnboardDialog({
                containerName: candidate.containerName ?? "",
                environment: candidate.environment ?? "",
            })
            break
        default:
            if (container) openOnboardDialog(container, [], candidate.environment ?? "")
    }
}
