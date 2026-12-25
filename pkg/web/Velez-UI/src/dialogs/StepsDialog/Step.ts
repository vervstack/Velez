import type {ComponentType} from 'react';

export type StepScreenProps<TContext> = TContext & {
    goNext?(): void;
    goToStep?(index: number): void;
    updateContext(partial: Partial<TContext>): void;
};

export interface Step<TContext> {
    name: string;
    label?: string;
    nextLabel?: string;
    nextLabelFor?(context: TContext): string;
    nextTooltipFor?(context: TContext): string | undefined;
    isNextHidden?: boolean;
    isBusy?(context: TContext): boolean;
    component: ComponentType<StepScreenProps<TContext>>;
    canProceed?(context: TContext): boolean;
}

export interface ConfirmFinishProps<TContext> {
    context: TContext;
    onConfirm(): void;
    onCancel(): void;
}

export interface FinalStepProps<TContext> {
    context: TContext;
    onClose(): void;
    onBack?(): void;
}
