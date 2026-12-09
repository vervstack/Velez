import Button from '@/components/base/Button.tsx';
import cls from '@/dialogs/StepsDialog/StepsDialogFooter.module.css';

interface StepsDialogFooterProps {
    isLastStep: boolean;
    nextLabel?: string;
    nextTooltip?: string;
    isNextHidden?: boolean;
    isBackDisabled?: boolean;
    canProceed: boolean;
    isLoading?: boolean;
    loadingHint?: string;
    onBack(): void;
    onNext(): void;
}

export default function StepsDialogFooter(
    {isLastStep, nextLabel, nextTooltip, canProceed, isLoading, loadingHint, isNextHidden, isBackDisabled, onBack, onNext}: StepsDialogFooterProps) {
    return (
        <div className={cls.StepsDialogFooterContainer}>
            <div className={cls.StepsDialogFooterWrapper}>
                {isLoading && loadingHint && (
                    <span className={cls.LoadingHint}>{loadingHint}</span>
                )}

                <Button variant="ghost" onClick={onBack} disabled={isBackDisabled}>
                    Back
                </Button>

                {!isNextHidden && (
                    <Button variant="primary" onClick={onNext} disabled={!canProceed} tooltipContent={nextTooltip}>
                        {nextLabel ?? (isLastStep ? 'Finish' : 'Next')}
                    </Button>
                )}
            </div>
        </div>
    );
}
