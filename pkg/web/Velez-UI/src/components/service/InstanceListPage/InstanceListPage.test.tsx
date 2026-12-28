import {describe, expect, it, vi} from "vitest";
import {fireEvent, render, screen} from "@testing-library/react";

import InstanceListPage, {type InstanceListData} from "./InstanceListPage.tsx";

vi.mock("@/widgets/ProvisioningRow/ProvisioningRow.tsx", () => ({
    default: ({task}: {task: {entityId?: string}}) => <div>provisioning {task.entityId}</div>,
}));

interface Item { id: string; label: string }

function ItemView({item}: {item: Item}) {
    return <div>row {item.label}</div>;
}

function renderPage(data: InstanceListData<Item>, onCreate = vi.fn()) {
    render(
        <InstanceListPage<Item>
            title="Postgres"
            noun="database"
            createLabel="Create postgres"
            onCreate={onCreate}
            useItems={() => data}
            getKey={(item) => item.id}
            ItemComponent={ItemView}
            errorMessage="Failed to load Postgres instances."
            columns={["Name"]}
            provisioning={{noun: "database", queryKey: ["pg"]}}
        />,
    );
    return onCreate;
}

describe("InstanceListPage", () => {
    it("renders a skeleton loader and no create button while the items call is loading", () => {
        renderPage({items: [], isLoading: true});
        expect(screen.getByTestId("instance-list-skeleton")).toHaveAttribute("aria-busy", "true");
        expect(screen.queryByText("Let's create your first database")).toBeNull();
        expect(screen.queryByText("Create postgres")).toBeNull();
    });

    it("puts the rocket CTA at center when empty and hides the top-right button", () => {
        const onCreate = renderPage({items: [], isLoading: false});
        const cta = screen.getByRole("button", {name: "Let's create your first database"});
        expect(cta.querySelector("svg")).toBeTruthy();
        expect(screen.queryByText("Create postgres")).toBeNull();
        expect(cta.closest('[data-testid="instance-empty-state"]')).toBeTruthy();
        fireEvent.click(cta);
        expect(onCreate).toHaveBeenCalledTimes(1);
    });

    it("moves create to the top-right toolbar and renders ItemComponent for each item when non-empty", () => {
        renderPage({items: [{id: "1", label: "alpha"}], isLoading: false});
        expect(screen.getByRole("button", {name: "Create postgres"})).toBeTruthy();
        expect(screen.queryByText("Let's create your first database")).toBeNull();
        expect(screen.getByText("row alpha")).toBeTruthy();
        expect(screen.getByTestId("instance-list")).toBeTruthy();
    });

    it("keeps the list visible with provisioning rows when only a create task exists", () => {
        renderPage({items: [], isLoading: false, tasks: [{taskId: "t1", entityId: "orders"} as never]});
        expect(screen.getByText("provisioning orders")).toBeTruthy();
        expect(screen.queryByText("Let's create your first database")).toBeNull();
        expect(screen.getByRole("button", {name: "Create postgres"})).toBeTruthy();
    });

    it("shows a retryable error state on query error", () => {
        const refetch = vi.fn();
        renderPage({items: [], isLoading: false, isError: true, refetch});
        fireEvent.click(screen.getByRole("button", {name: "Retry"}));
        expect(refetch).toHaveBeenCalledTimes(1);
        expect(screen.queryByText("Let's create your first database")).toBeNull();
    });
});
