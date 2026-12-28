import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {beforeEach, describe, expect, it, vi} from "vitest"

import DindCertificateSection from "@/pages/service/widgets/DindCertificateSection.tsx"
import {useDindCertificateQuery, IssueDindCertificateMutation} from "@/processes/queries/dinds.ts"

vi.mock("@tanstack/react-query", () => ({
    useQuery: () => ({isLoading: false, data: {caPem: "CA-PEM", certPem: "CERT-PEM", keyPem: "KEY-PEM"}}),
}))
vi.mock("@/processes/queries/dinds.ts", () => ({
    useDindCertificateQuery: vi.fn(),
    IssueDindCertificateMutation: vi.fn(),
}))
vi.mock("@/processes/api/dinds.ts", () => ({dindsService: {getDindClientBundle: vi.fn()}}))
vi.mock("@/app/hooks/dialog/Dialog.tsx", () => ({useDialog: () => ({OpenDialog: vi.fn(), CloseDialog: vi.fn()})}))
vi.mock("@/app/hooks/toaster/Toaster.ts", () => ({useToaster: () => ({catchGrpc: vi.fn(), bake: vi.fn()})}))
vi.mock("@/dialogs/IssueDindCertificateDialog/IssueDindCertificateDialog.tsx", () => ({default: () => null}))

describe("DindCertificateSection", () => {
    beforeEach(() => {
        vi.clearAllMocks()
        vi.mocked(useDindCertificateQuery).mockReturnValue({
            data: {hasCertificate: true, socketExposed: true, socketHostPort: 24567, caPem: "CA-PEM"},
        } as ReturnType<typeof useDindCertificateQuery>)
        vi.mocked(IssueDindCertificateMutation).mockReturnValue(
            {mutateAsync: vi.fn()} as unknown as ReturnType<typeof IssueDindCertificateMutation>)
        Object.assign(navigator, {clipboard: {writeText: vi.fn().mockResolvedValue(undefined)}})
    })

    it("copies the IP + port and individual PEM values", async () => {
        render(<DindCertificateSection name="dind-1"/>)
        const copyButtons = screen.getAllByRole("button", {name: "Copy"})
        fireEvent.click(copyButtons[0])
        await waitFor(() => expect(navigator.clipboard.writeText).toHaveBeenCalledWith(`${window.location.hostname}:24567`))
        fireEvent.click(copyButtons[3])
        await waitFor(() => expect(navigator.clipboard.writeText).toHaveBeenCalledWith("CA-PEM"))
        fireEvent.click(copyButtons[4])
        await waitFor(() => expect(navigator.clipboard.writeText).toHaveBeenCalledWith("CERT-PEM"))
    })

    it("falls back to textarea copy when navigator.clipboard is unavailable over HTTP", async () => {
        Object.defineProperty(navigator, "clipboard", {value: undefined, configurable: true})
        const execCommand = vi.fn().mockReturnValue(true)
        Object.defineProperty(document, "execCommand", {value: execCommand, configurable: true})
        render(<DindCertificateSection name="dind-1"/>)
        fireEvent.click(screen.getAllByRole("button", {name: "Copy"})[0])
        await waitFor(() => expect(execCommand).toHaveBeenCalledWith("copy"))
        expect(await screen.findByRole("button", {name: "Copied"})).toBeTruthy()
    })
})
