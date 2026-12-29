import {beforeEach, describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen, waitFor} from "@testing-library/react"
import {QueryClient, QueryClientProvider} from "@tanstack/react-query"

import ImageVersionPicker from "@/dialogs/CreateServiceDialog/components/ImageVersionPicker/ImageVersionPicker.tsx"
import {FetchImageVersionsForImage, ListImages} from "@/processes/api/velez.ts"

vi.mock("@/processes/api/velez.ts", async (importOriginal) => ({
    ...(await importOriginal<typeof import("@/processes/api/velez.ts")>()),
    ListImages: vi.fn(),
    FetchImageVersionsForImage: vi.fn(),
}))

function renderPicker(image = "couchdb", tag = "latest") {
    const onImageChange = vi.fn()
    const onTagChange = vi.fn()
    const qc = new QueryClient({defaultOptions: {queries: {retry: false}}})
    render(
        <QueryClientProvider client={qc}>
            <ImageVersionPicker image={image} tag={tag} onImageChange={onImageChange} onTagChange={onTagChange}/>
        </QueryClientProvider>,
    )
    return {onImageChange, onTagChange}
}

describe("ImageVersionPicker", () => {
    beforeEach(() => {
        vi.clearAllMocks()
        vi.mocked(ListImages).mockResolvedValue({images: [{name: "postgres"}, {name: "postgres:alpine"}]} as never)
        vi.mocked(FetchImageVersionsForImage).mockResolvedValue({tags: ["latest", "16", "15"]} as never)
    })

    it("shows current image and version values on the dropdown triggers", () => {
        renderPicker("couchdb", "3.5.1")

        expect(screen.getByText("couchdb")).toBeInTheDocument()
        expect(screen.getByText("3.5.1")).toBeInTheDocument()
    })

    it("searches Docker Hub and reports a picked image", async () => {
        const {onImageChange} = renderPicker("postgres", "18")
        const triggers = screen.getAllByRole("button", {expanded: false})

        fireEvent.click(triggers[0])
        await waitFor(() => expect(ListImages).toHaveBeenCalled())
        fireEvent.change(await screen.findByPlaceholderText("Search Docker Hub"), {target: {value: "pos"}})
        await waitFor(() => expect(ListImages).toHaveBeenCalledWith("pos", expect.any(Object)))

        const options = await screen.findAllByText("postgres")
        const optionRow = options.find(el => el.className.includes("OptionRow"))
        expect(optionRow).toBeDefined()
        fireEvent.mouseDown(optionRow!)

        expect(onImageChange).toHaveBeenCalledWith("postgres")
    })

    it("loads tags for the image and reports a picked version", async () => {
        const {onTagChange} = renderPicker("postgres", "18")

        await waitFor(() => expect(FetchImageVersionsForImage).toHaveBeenCalledWith("postgres"), {timeout: 2000})

        const triggers = screen.getAllByRole("button", {expanded: false})
        fireEvent.click(triggers[triggers.length - 1])

        await screen.findAllByText("16")
        const optionRow = screen.getAllByText("16").find(el => el.className.includes("OptionRow"))
        expect(optionRow).toBeDefined()
        fireEvent.mouseDown(optionRow!)

        expect(onTagChange).toHaveBeenCalledWith("16")
    })
})
