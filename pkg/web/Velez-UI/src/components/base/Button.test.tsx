import { describe, expect, it, vi } from "vitest";
import { fireEvent, render, screen } from "@testing-library/react";

import Button from "@/components/base/Button.tsx";

describe("Button", () => {
    it("renders children and defaults to type='button'", () => {
        render(<Button>Save</Button>);

        const btn = screen.getByRole("button", { name: "Save" });
        expect(btn).toBeInTheDocument();
        expect(btn).toHaveAttribute("type", "button");
    });

    it("calls onClick when enabled", () => {
        const onClick = vi.fn();
        render(<Button onClick={onClick}>Click me</Button>);

        fireEvent.click(screen.getByRole("button", { name: "Click me" }));
        expect(onClick).toHaveBeenCalledTimes(1);
    });

    it("does not call onClick when disabled or isDisabled", () => {
        const onClick = vi.fn();
        const { rerender } = render(
            <Button onClick={onClick} disabled>
                Disabled
            </Button>
        );

        const btn = screen.getByRole("button", { name: "Disabled" });
        expect(btn).toBeDisabled();
        fireEvent.click(btn);
        expect(onClick).not.toHaveBeenCalled();

        rerender(
            <Button onClick={onClick} isDisabled>
                IsDisabled
            </Button>
        );

        const btn2 = screen.getByRole("button", { name: "IsDisabled" });
        expect(btn2).toBeDisabled();
        fireEvent.click(btn2);
        expect(onClick).not.toHaveBeenCalled();
    });

    it("sets aria-label and tooltip data attributes", () => {
        render(
            <Button ariaLabel="Close dialog" tooltipContent="Close">
                X
            </Button>
        );

        const btn = screen.getByRole("button", { name: "Close dialog" });
        expect(btn).toHaveAttribute("data-tooltip-id", "root-tooltip");
        expect(btn).toHaveAttribute("data-tooltip-content", "Close");
    });

    it("renders leftIcon alongside children", () => {
        render(
            <Button leftIcon={<span data-testid="left-icon">*</span>}>
                With Icon
            </Button>
        );

        expect(screen.getByTestId("left-icon")).toBeInTheDocument();
        expect(screen.getByRole("button", { name: /With Icon/ })).toBeInTheDocument();
    });
});
