import {describe, expect, it, vi} from "vitest"
import {fireEvent, render, screen} from "@testing-library/react"

import ImageVersionPicker from "@/dialogs/CreateServiceDialog/components/ImageVersionPicker/ImageVersionPicker.tsx"

function renderPicker(image = "couchdb", tag = "latest") {
    const onImageChange = vi.fn()
    const onTagChange = vi.fn()
    render(<ImageVersionPicker image={image} tag={tag} onImageChange={onImageChange} onTagChange={onTagChange}/>)
    return {onImageChange, onTagChange}
}

describe("ImageVersionPicker", () => {
    it("shows editable image and version inputs prefilled with current values", () => {
        renderPicker("couchdb", "3.5.1")

        expect(screen.getByDisplayValue("couchdb")).toBeEnabled()
        expect(screen.getByDisplayValue("3.5.1")).toBeEnabled()
    })

    it("reports typed image and version values", () => {
        const {onImageChange, onTagChange} = renderPicker()

        fireEvent.change(screen.getByDisplayValue("couchdb"), {target: {value: "apache/couchdb"}})
        fireEvent.change(screen.getByDisplayValue("latest"), {target: {value: "3.4"}})

        expect(onImageChange).toHaveBeenCalledWith("apache/couchdb")
        expect(onTagChange).toHaveBeenCalledWith("3.4")
    })

    it("flags an empty image", () => {
        renderPicker("", "latest")

        expect(screen.getByText("Image is required")).toBeInTheDocument()
    })
})
