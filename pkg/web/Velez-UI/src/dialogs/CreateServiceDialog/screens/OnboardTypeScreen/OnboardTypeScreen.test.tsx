import {describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import {ServicePattern} from "@/app/api/velez"
import OnboardTypeScreen from "@/dialogs/CreateServiceDialog/screens/OnboardTypeScreen/OnboardTypeScreen.tsx"
import {initialOnboardContext, OnboardContext} from "@/dialogs/CreateServiceDialog/processes/onboardContext.ts"

const couch = {
    id: "cb", name: "couchdb", suggestedPattern: ServicePattern.SERVICE_PATTERN_COUCHDB,
}
const pg = {
    id: "pg", name: "postgres", suggestedPattern: ServicePattern.SERVICE_PATTERN_POSTGRES,
}
const vpn = {id: "vpn", name: "ts", networkOwnerContainerId: "cb"}

function renderScreen(context: OnboardContext, goToStep = vi.fn()) {
    const updateContext = vi.fn()
    render(<OnboardTypeScreen {...context} updateContext={updateContext} goToStep={goToStep}/>)
    return {updateContext, goToStep}
}

describe("OnboardTypeScreen", () => {
    it("autoselects couchdb and disables registry/postgres/runner types for a couchdb service container", () => {
        const context = {...initialOnboardContext(couch, [vpn]), screen: undefined}
        const {updateContext} = renderScreen(context)

        expect(updateContext).toHaveBeenCalledWith({screen: "couchdb"})
        expect(screen.getByText("PostgreSQL").closest("button")).toBeDisabled()
        expect(screen.getByText("Container registry").closest("button")).toBeDisabled()
        expect(screen.getByText("GitHub runner").closest("button")).toBeDisabled()
        expect(screen.getByText("GitLab runner").closest("button")).toBeDisabled()
        expect(screen.getByText("Generic container/image").closest("button")).toBeEnabled()
        expect(screen.getByText("CouchDB").closest("button")).toBeEnabled()
    })

    it("keeps couchdb selectable when tailscale is root and couchdb is service", () => {
        const context = initialOnboardContext(couch, [vpn])
        context.roles = {rootId: "vpn", explicitServiceId: "cb"}
        context.screen = undefined
        const {updateContext} = renderScreen(context)

        expect(updateContext).toHaveBeenCalledWith({screen: "couchdb"})
        expect(screen.getByText("CouchDB").closest("button")).toBeEnabled()
        expect(screen.getByText("PostgreSQL").closest("button")).toBeDisabled()
    })

    it("enables only postgres and generic for a postgres service container and offers Switch to pack couchdb", () => {
        const context = initialOnboardContext(couch, [pg, vpn])
        context.containers = [couch, pg, vpn]
        context.roles = {rootId: "vpn", explicitServiceId: "pg"}
        context.screen = "postgres"
        const {updateContext, goToStep} = renderScreen(context)

        expect(screen.getByText("PostgreSQL").closest("button")).toBeEnabled()
        expect(screen.getByText("CouchDB").closest("button")).toBeDisabled()
        expect(screen.getByText("Container registry").closest("button")).toBeDisabled()
        expect(document.querySelector('[data-tooltip-content="This type is available if you switch service container to couchdb"]'))
            .not.toBeNull()

        expect(screen.queryAllByRole("button", {name: "Switch"})).toHaveLength(1)

        fireEvent.click(screen.getByRole("button", {name: "Switch"}))

        expect(updateContext).toHaveBeenCalledWith({
            roles: {rootId: "vpn", explicitServiceId: "cb"},
            screen: "couchdb",
            form: undefined,
        })
        expect(goToStep).toHaveBeenCalledWith(0)
    })

    it("updates the context when an enabled type card is clicked", () => {
        const {updateContext} = renderScreen(initialOnboardContext(couch, [vpn]))

        fireEvent.click(screen.getByText("Generic container/image"))

        expect(updateContext).toHaveBeenCalledWith({screen: "generic"})
    })
})
