import {beforeEach, describe, expect, it, vi} from "vitest"

import {openOnboardDialog} from "@/dialogs/CreateServiceDialog/openOnboardDialog.tsx"
import {openWebServerOnboardDialog} from "@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx"
import {openOnboardCouchdbInstanceDialog} from "@/dialogs/OnboardCouchdbInstanceDialog/OnboardCouchdbInstanceDialog.tsx"
import {openOnboardS3InstanceDialog} from "@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.tsx"
import {openOnboardVcnNetworkDialog} from "@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.tsx"
import {openCandidateOnboardingDialog} from "@/processes/onboarding/openCandidateOnboarding.ts"

vi.mock("@/dialogs/CreateServiceDialog/openOnboardDialog.tsx", () => ({openOnboardDialog: vi.fn()}))
vi.mock("@/dialogs/CreateServiceDialog/openWebServerOnboardDialog.tsx", () => ({openWebServerOnboardDialog: vi.fn()}))
vi.mock("@/dialogs/OnboardCouchdbInstanceDialog/OnboardCouchdbInstanceDialog.tsx", () => ({openOnboardCouchdbInstanceDialog: vi.fn()}))
vi.mock("@/dialogs/OnboardS3InstanceDialog/OnboardS3InstanceDialog.tsx", () => ({openOnboardS3InstanceDialog: vi.fn()}))
vi.mock("@/dialogs/OnboardVcnNetworkDialog/OnboardVcnNetworkDialog.tsx", () => ({openOnboardVcnNetworkDialog: vi.fn()}))

beforeEach(() => vi.clearAllMocks())

describe("openCandidateOnboardingDialog", () => {
    it.each([
        ["couchdb", openOnboardCouchdbInstanceDialog],
        ["s3", openOnboardS3InstanceDialog],
        ["headscale", openOnboardVcnNetworkDialog],
    ])("opens the %s dialog", (serviceType, openDialog) => {
        const candidate = {containerId: "root", serviceType}
        openCandidateOnboardingDialog(candidate)
        expect(openDialog).toHaveBeenCalledWith(candidate)
    })

    it("opens webserver onboarding with the candidate selection", () => {
        openCandidateOnboardingDialog({serviceType: "webserver", containerName: "proxy", environment: "production"})
        expect(openWebServerOnboardDialog).toHaveBeenCalledWith({containerName: "proxy", environment: "production"})
    })

    it("opens generic onboarding with the loaded container and environment", () => {
        const container = {id: "root"}
        openCandidateOnboardingDialog({serviceType: "postgres", environment: "production"}, container)
        expect(openOnboardDialog).toHaveBeenCalledWith(container, [], "production")
    })
})
