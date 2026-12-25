import {describe, expect, it} from "vitest"

import {ServicePattern} from "@/app/api/velez"
import {hasRoleChange} from "@/dialogs/CreateServiceDialog/processes/registerRoles.ts"
import type {DockerContainer} from "@/app/api/velez"
import {
    enabledScreensOf,
    initialOnboardContext,
    isReviewReady,
    isRootChanged,
    isTypeStepReady,
    nameOfContainer,
    networkModeOf,
    OnboardContext,
    selectedScreenOf,
    serviceNameOf,
} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"

const root: DockerContainer = {id: "root", name: "app", networks: [{networkName: "bridge"}, {networkName: "backend"}]}
const sidecar: DockerContainer = {id: "side", name: "vpn", networkOwnerContainerId: "root"}

function newContext(overrides: Partial<OnboardContext> = {}): OnboardContext {
    return {...initialOnboardContext(root, [sidecar]), ...overrides}
}

describe("initialOnboardContext", () => {
    it("lists the clicked container first and roots the roles on it", () => {
        const context = initialOnboardContext(root, [sidecar])

        expect(context.containers).toEqual([root, sidecar])
        expect(context.roles).toEqual({rootId: "root"})
        expect(context.screen).toBeUndefined()
    })

    it("autoselects the suggested adoptable screen for a well-known image", () => {
        const couchdb = {...root, suggestedPattern: ServicePattern.SERVICE_PATTERN_COUCHDB}
        const context = initialOnboardContext(couchdb, [])

        expect(context.screen).toBe("couchdb")
        expect(selectedScreenOf(context)).toBe("couchdb")
    })
})

describe("nameOfContainer", () => {
    it("returns the name of a known container and an empty string otherwise", () => {
        const context = newContext()

        expect(nameOfContainer(context, "side")).toBe("vpn")
        expect(nameOfContainer(context, "missing")).toBe("")
    })
})

describe("serviceNameOf", () => {
    it("prefers the draft over the service container name", () => {
        expect(serviceNameOf(newContext({serviceNameDraft: "custom"}))).toBe("custom")
    })

    it("falls back to the name of the service container", () => {
        expect(serviceNameOf(newContext())).toBe("app")
        expect(serviceNameOf(newContext({roles: {rootId: "root", explicitServiceId: "side"}}))).toBe("vpn")
    })
})

describe("role flags", () => {
    const cases = [
        {name: "untouched", roles: {rootId: "root"}, isRootChanged: false, hasRoleChange: false},
        {name: "service moved", roles: {rootId: "root", explicitServiceId: "side"}, isRootChanged: false, hasRoleChange: true},
        {name: "root moved", roles: {rootId: "side"}, isRootChanged: true, hasRoleChange: true},
    ]

    for (const tc of cases) {
        it(`reports ${tc.name}`, () => {
            const context = newContext({roles: tc.roles})

            expect(isRootChanged(context)).toBe(tc.isRootChanged)
            expect(hasRoleChange(context.roles, context.container.id ?? "")).toBe(tc.hasRoleChange)
        })
    }
})

describe("screens", () => {
    const couchRoot = {...root, suggestedPattern: ServicePattern.SERVICE_PATTERN_COUCHDB}

    it("enables generic plus the service container's suggested pattern and no other types", () => {
        expect(enabledScreensOf(newContext())).toEqual(["generic"])
        expect(enabledScreensOf(initialOnboardContext(couchRoot, [sidecar]))).toEqual(["generic", "couchdb"])
    })

    it("keeps couchdb enabled when the root moves to the sidecar and couchdb stays the service", () => {
        const context = initialOnboardContext(couchRoot, [sidecar])
        context.roles = {rootId: "side", explicitServiceId: "root"}
        context.containers = [couchRoot, sidecar]

        expect(enabledScreensOf(context)).toEqual(["generic", "couchdb"])
        expect(selectedScreenOf({...context, screen: undefined})).toBe("couchdb")
    })

    it("keeps couchdb service when the user marks couchdb as service after switching root to tailscale", () => {
        const context = initialOnboardContext(couchRoot, [sidecar])
        context.roles = {rootId: "side", explicitServiceId: "root"}

        expect(selectedScreenOf(context)).toBe("couchdb")
    })

    it("selects generic when the service container's image has no known pattern", () => {
        const context = newContext({roles: {rootId: "side"}, screen: undefined})

        expect(enabledScreensOf(context)).toEqual(["generic"])
        expect(selectedScreenOf(context)).toBe("generic")
        expect(isTypeStepReady(context)).toBe(true)
    })

    it("drops a stale screen choice that is no longer enabled", () => {
        const context = newContext({screen: "postgres"})

        expect(selectedScreenOf(context)).toBe("generic")
        expect(isTypeStepReady(context)).toBe(true)
    })
})

describe("networkModeOf", () => {
    it("joins the network names of the original root", () => {
        expect(networkModeOf(root, newContext())).toBe("bridge, backend")
    })

    it("falls back to default without networks", () => {
        expect(networkModeOf({id: "x", name: "x"}, newContext())).toBe("default")
    })

    it("names the owner container for a network member", () => {
        expect(networkModeOf(sidecar, newContext())).toBe("container:app")
    })

    it("falls back to the original container name when the owner is unknown", () => {
        const orphan: DockerContainer = {id: "o", name: "o", networkOwnerContainerId: "gone"}

        expect(networkModeOf(orphan, newContext())).toBe("container:app")
    })
})

describe("isReviewReady", () => {
    const githubForm = {
        request: {
            runner: {
                provider: "GITHUB",
                scope: "REPO",
                target: "owner/repo",
                accessToken: "ghp_token",
            },
        },
        isRecreating: false,
        hasPublishedPorts: false,
    } as never as import("@/dialogs/CreateServiceDialog/processes/onboardContext.ts").OnboardFormState

    it("lets a non-runner form proceed once the request is built", () => {
        const context = newContext({
            form: {request: {} as never, isRecreating: false, hasPublishedPorts: false},
        })

        expect(isReviewReady(context)).toBe(true)
    })

    it("blocks a github runner form until its credentials were checked", () => {
        const context = newContext({form: githubForm})

        expect(isReviewReady(context)).toBe(false)
    })

    it("lets a github runner form proceed once the checked signature matches", () => {
        const checked = {
            ...githubForm,
            credentialsChecked: ["REPO", "owner/repo", "ghp_token"].join("\n"),
        }

        expect(isReviewReady(newContext({form: checked}))).toBe(true)
    })

    it("blocks again when the token changes after a successful check", () => {
        const checked = {
            ...githubForm,
            credentialsChecked: ["REPO", "owner/repo", "ghp_token"].join("\n"),
        }
        const edited = {
            ...checked,
            request: {
                runner: {...githubForm.request!.runner!, accessToken: "ghp_other"},
            },
        } as never as import("@/dialogs/CreateServiceDialog/processes/onboardContext.ts").OnboardFormState

        expect(isReviewReady(newContext({form: edited}))).toBe(false)
    })

    it("blocks while a credentials error is set", () => {
        const failed = {...githubForm, credentialsError: "token rejected by GitHub"}

        expect(isReviewReady(newContext({form: failed}))).toBe(false)
    })

    it("does not gate gitlab runner forms", () => {
        const gitlabForm = {
            ...githubForm,
            request: {
                runner: {...githubForm.request!.runner!, provider: "GITLAB"},
            },
        } as never as import("@/dialogs/CreateServiceDialog/processes/onboardContext.ts").OnboardFormState

        expect(isReviewReady(newContext({form: gitlabForm}))).toBe(true)
    })
})
