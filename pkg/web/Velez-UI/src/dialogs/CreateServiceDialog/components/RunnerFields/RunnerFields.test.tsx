import {describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import {RunnerProvider, RunnerScope} from "@/app/api/velez"
import type {RunnerForm} from "@/dialogs/CreateServiceDialog/processes/buildRegisterContainerRequest.ts"
import RunnerFields from "@/dialogs/CreateServiceDialog/components/RunnerFields/RunnerFields.tsx"

const FORM: RunnerForm = {
    provider: RunnerProvider.GITHUB,
    scope: RunnerScope.REPO,
    target: "acme/app",
    baseUrl: "",
    labels: "",
    dockerImage: "",
    concurrent: "",
    accessToken: "",
    registrationToken: "",
}

function renderFields(form: RunnerForm, isRegistrationTokenFound = false) {
    const onChange = vi.fn()
    render(<RunnerFields form={form} isRegistrationTokenFound={isRegistrationTokenFound} onChange={onChange}/>)
    return {onChange}
}

describe("RunnerFields", () => {
    it("reports an edited target on top of the rest of the form", () => {
        const {onChange} = renderFields(FORM)

        fireEvent.change(screen.getByDisplayValue("acme/app"), {target: {value: "acme/other"}})

        expect(onChange).toHaveBeenCalledWith({...FORM, target: "acme/other"})
    })

    it("shows the gitlab-only fields only for gitlab", () => {
        renderFields({...FORM, provider: RunnerProvider.GITLAB})
        expect(screen.getByText("GitLab Base URL")).toBeInTheDocument()
        expect(screen.getByText("Concurrent jobs (optional)")).toBeInTheDocument()
    })

    it("hides the gitlab-only fields for github", () => {
        renderFields(FORM)

        expect(screen.queryByText("GitLab Base URL")).not.toBeInTheDocument()
        expect(screen.queryByText("Concurrent jobs (optional)")).not.toBeInTheDocument()
    })

    it("notes a found registration token only when one was found", () => {
        renderFields(FORM, true)

        expect(screen.getByText(/registration token was found in the container/)).toBeInTheDocument()
    })

    it("shows no note when no registration token was found", () => {
        renderFields(FORM)

        expect(screen.queryByText(/was found in the container/)).not.toBeInTheDocument()
    })
})

describe("RunnerFields token masking", () => {
    it("renders the access token and registration token as password inputs", () => {
        renderFields({...FORM, accessToken: "ghp_secret", registrationToken: "reg_secret"})

        const accessTokenInput = screen.getByDisplayValue("ghp_secret")
        const registrationTokenInput = screen.getByDisplayValue("reg_secret")

        expect(accessTokenInput).toHaveAttribute("type", "password")
        expect(accessTokenInput).toHaveAttribute("autocomplete", "off")
        expect(registrationTokenInput).toHaveAttribute("type", "password")
        expect(registrationTokenInput).toHaveAttribute("autocomplete", "off")
    })
})

describe("RunnerFields registration token nudge", () => {
    it("shows the 1-hour expiry hint for a registration-shaped github token", () => {
        renderFields({...FORM, accessToken: "AAD2M2R7abcdefghijklmnopqrstuvw"})

        expect(screen.getByText(/This looks like a runner registration token/)).toBeInTheDocument()
        expect(screen.getByRole("link", {name: "Issue a PAT"}))
            .toHaveAttribute("href", "https://github.com/settings/personal-access-tokens/new")
        expect(screen.getByRole("link", {name: "Issue a PAT"})).toHaveAttribute("target", "_blank")
    })

    it("hides the hint for a pat-shaped token and for an empty field", () => {
        const {rerender} = render(
            <RunnerFields form={{...FORM, accessToken: "ghp_abcdefghijklmnop"}} isRegistrationTokenFound={false}
                          onChange={vi.fn()}/>,
        )

        expect(screen.queryByText(/This looks like a runner registration token/)).not.toBeInTheDocument()

        rerender(
            <RunnerFields form={{...FORM, accessToken: ""}} isRegistrationTokenFound={false} onChange={vi.fn()}/>,
        )

        expect(screen.queryByText(/This looks like a runner registration token/)).not.toBeInTheDocument()
    })

    it("never shows the nudge for gitlab", () => {
        renderFields({...FORM, provider: RunnerProvider.GITLAB, accessToken: "AAD2M2R7abcdefghijklmnopqrstuvw"})

        expect(screen.queryByText(/This looks like a runner registration token/)).not.toBeInTheDocument()
    })
})

describe("RunnerFields helper links", () => {
    it("links to the repo runner settings once the github target is filled", () => {
        renderFields(FORM)

        const link = screen.getByRole("link", {name: "Runner settings"})
        expect(link).toHaveAttribute("href", "https://github.com/acme/app/settings/actions/runners/new")
        expect(link).toHaveAttribute("target", "_blank")
    })

    it("links to the org runner settings for org scope", () => {
        renderFields({...FORM, scope: RunnerScope.ORG, target: "acme"})

        expect(screen.getByRole("link", {name: "Runner settings"}))
            .toHaveAttribute("href", "https://github.com/organizations/acme/settings/actions/runners/new")
    })

    it("hides the runner settings link without a target", () => {
        renderFields({...FORM, target: ""})

        expect(screen.queryByRole("link", {name: "Runner settings"})).not.toBeInTheDocument()
    })

    it("links to the gitlab project access tokens once base url and target are filled", () => {
        renderFields({
            ...FORM, provider: RunnerProvider.GITLAB,
            baseUrl: "https://gitlab.example.com", target: "group/project",
        })

        const link = screen.getByRole("link", {name: "Project access tokens"})
        expect(link)
            .toHaveAttribute("href", "https://gitlab.example.com/group/project/-/settings/access_tokens")
        expect(link).toHaveAttribute("target", "_blank")
    })

    it("hides the gitlab link while base url or target are missing", () => {
        const {rerender} = render(
            <RunnerFields form={{...FORM, provider: RunnerProvider.GITLAB, baseUrl: "", target: "group/project"}}
                          isRegistrationTokenFound={false} onChange={vi.fn()}/>,
        )

        expect(screen.queryByRole("link", {name: "Project access tokens"})).not.toBeInTheDocument()

        rerender(
            <RunnerFields form={{...FORM, provider: RunnerProvider.GITLAB, baseUrl: "https://gitlab.example.com", target: ""}}
                          isRegistrationTokenFound={false} onChange={vi.fn()}/>,
        )

        expect(screen.queryByRole("link", {name: "Project access tokens"})).not.toBeInTheDocument()
    })
})
