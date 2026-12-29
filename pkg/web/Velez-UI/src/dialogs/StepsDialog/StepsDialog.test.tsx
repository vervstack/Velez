import {useState} from "react"
import {Input} from "@vervstack/chures"
import {afterEach, beforeEach, describe, expect, it, vi} from 'vitest';
import {fireEvent, render, screen} from '@testing-library/react';

import StepsDialog from '@/dialogs/StepsDialog/StepsDialog.tsx';
import {ConfirmFinishProps, StepScreenProps} from '@/dialogs/StepsDialog/Step.ts';
import {useDialog} from '@/app/hooks/dialog/Dialog.tsx';
import Button from '@/components/base/Button.tsx';

interface TestContext {
    name: string;
}

function FirstScreen({name, updateContext}: StepScreenProps<TestContext>) {
    return (
        <div>
            <span>First screen</span>
            <span data-testid="name-value">{name}</span>
            <Button onClick={() => updateContext({name: 'updated-by-step-one'})}>
                Set name
            </Button>
        </div>
    );
}

function SecondScreen({name}: StepScreenProps<TestContext>) {
    return (
        <div>
            <span>Second screen</span>
            <span data-testid="name-value">{name}</span>
        </div>
    );
}

function LocalStateScreen() {
    const [value, setValue] = useState("")
    return <Input aria-label="Local field" value={value} setValue={setValue}/>
}

function TestFinalStep({context, onClose, onBack}: {context: TestContext; onClose(): void; onBack?(): void}) {
    return (
        <div>
            <span>Final screen</span>
            <span data-testid="final-name-value">{context.name}</span>
            <button onClick={onClose}>Close final</button>
            <button onClick={onBack}>Back to form</button>
        </div>
    );
}

// Captured once, before any test spies on it — zustand's setState merges by
// creating a new state object each call, so a spy installed via
// `vi.spyOn(useDialog.getState(), 'CloseDialog')` gets copied by reference
// into every subsequent merged state. `vi.restoreAllMocks()` only restores
// the property on the specific (now-stale) object it was originally taken
// from, not the store's current object, so the mocked function otherwise
// leaks into later tests. Forcing CloseDialog back to this pristine
// reference before each test keeps every test's spy independent.
function TestConfirmFinish({context, onConfirm, onCancel}: ConfirmFinishProps<TestContext>) {
    return (
        <div>
            <span>Confirm screen</span>
            <span>{context.name}</span>
            <button onClick={onConfirm}>Confirm</button>
            <button onClick={onCancel}>Keep editing</button>
        </div>
    );
}

const pristineCloseDialog = useDialog.getState().CloseDialog;

beforeEach(() => {
    useDialog.setState({children: null, IsClickOffClosesDialog: true, CloseDialog: pristineCloseDialog});
});

afterEach(() => {
    vi.restoreAllMocks();
});

describe('StepsDialog', () => {
    it('renders the first step initially', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        expect(screen.getByText('First screen')).toBeInTheDocument();
        expect(screen.queryByText('Second screen')).not.toBeInTheDocument();
    });

    it('advances to the next step and returns with Back', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        fireEvent.click(screen.getByText('Next'));
        expect(screen.getByText('Second screen')).toBeInTheDocument();

        fireEvent.click(screen.getByText('Back'));
        expect(screen.getByText('First screen')).toBeInTheDocument();
    });

    it('keeps a context value set in step one visible in step two', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        fireEvent.click(screen.getByText('Set name'));
        fireEvent.click(screen.getByText('Next'));

        expect(screen.getByTestId('name-value')).toHaveTextContent('updated-by-step-one');
    });

    it('disables Next when the current step cannot proceed', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen, canProceed: () => false},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        expect(screen.getByText('Next')).toBeDisabled();
    });

    it('jumps back to a completed step when its stepper row is clicked', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', label: 'First', component: FirstScreen},
                    {name: 'second', label: 'Second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        fireEvent.click(screen.getByText('Next'));
        expect(screen.getByText('Second screen')).toBeInTheDocument();

        fireEvent.click(screen.getByText('First').closest('button')!);
        expect(screen.getByText('First screen')).toBeInTheDocument();
    });

    it('does not navigate when clicking the active step in the stepper', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', label: 'First', component: FirstScreen},
                    {name: 'second', label: 'Second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        fireEvent.click(screen.getByText('First').closest('button')!);
        expect(screen.getByText('First screen')).toBeInTheDocument();
    });

    it('calls onFinish with the final context and closes the dialog on Finish', () => {
        const onFinish = vi.fn();
        const closeSpy = vi.spyOn(useDialog.getState(), 'CloseDialog');

        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
                onFinish={onFinish}
            />
        );

        fireEvent.click(screen.getByText('Set name'));
        fireEvent.click(screen.getByText('Next'));
        fireEvent.click(screen.getByText('Finish'));

        expect(onFinish).toHaveBeenCalledWith({name: 'updated-by-step-one'});
        expect(closeSpy).toHaveBeenCalledTimes(1);
    });

    it('renders finalStep instead of closing when Finish is clicked and finalStep is provided', () => {
        const onFinish = vi.fn();
        const closeSpy = vi.spyOn(useDialog.getState(), 'CloseDialog');

        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', label: 'First', component: FirstScreen},
                    {name: 'second', label: 'Second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
                onFinish={onFinish}
                finalStep={TestFinalStep}
            />
        );

        fireEvent.click(screen.getByText('Set name'));
        fireEvent.click(screen.getByText('Next'));
        fireEvent.click(screen.getByText('Finish'));

        expect(onFinish).not.toHaveBeenCalled();
        expect(closeSpy).not.toHaveBeenCalled();

        expect(screen.getByText('Final screen')).toBeInTheDocument();
        expect(screen.getByTestId('final-name-value')).toHaveTextContent('updated-by-step-one');

        expect(screen.getByText('Second screen')).not.toBeVisible();
        expect(screen.getByText('Back')).not.toBeVisible();
        expect(screen.getByText('Finish')).not.toBeVisible();
    });

    it('sizes finalStep with the shared content-sized surface instead of fixed vw/vh sizes', async () => {
        const {default: progressCls} = await import('@/widgets/TaskProgressScreen/TaskProgressScreen.module.css');
        const {default: cls} = await import('@/dialogs/StepsDialog/StepsDialog.module.css');

        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', label: 'First', component: FirstScreen}]}
                initialContext={{name: 'initial'}}
                size="large"
                finalStep={TestFinalStep}
            />
        );

        const wizardContainer = screen.getByTestId('steps-dialog-container');
        expect(wizardContainer).toHaveClass(cls.Large);
        expect(wizardContainer).not.toHaveClass(progressCls.DialogSurface);

        fireEvent.click(screen.getByText('Finish'));

        const finalContainer = screen.getByTestId('steps-dialog-container');
        expect(finalContainer).toHaveClass(progressCls.DialogSurface);
        expect(finalContainer).not.toHaveClass(cls.Large);
        expect(finalContainer).not.toHaveClass(cls.Default);
    });

    it('returns from finalStep to the completed form with its context intact', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
                finalStep={TestFinalStep}
            />
        );

        fireEvent.click(screen.getByText('Set name'));
        fireEvent.click(screen.getByText('Next'));
        fireEvent.click(screen.getByText('Finish'));
        fireEvent.click(screen.getByText('Back to form'));

        expect(screen.getByText('Second screen')).toBeInTheDocument();
        expect(screen.getByTestId('name-value')).toHaveTextContent('updated-by-step-one');
        expect(screen.queryByText('Final screen')).not.toBeInTheDocument();
    });

    it('preserves local fields through confirmation and final screen', () => {
        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', component: LocalStateScreen}]}
                initialContext={{name: 'initial'}}
                confirmFinish={TestConfirmFinish}
                finalStep={TestFinalStep}
            />
        );
        fireEvent.change(screen.getByLabelText('Local field'), {target: {value: 'draft'}});
        fireEvent.click(screen.getByText('Finish'));
        fireEvent.click(screen.getByText('Confirm'));
        fireEvent.click(screen.getByText('Back to form'));
        expect(screen.getByLabelText('Local field')).toHaveValue('draft');
    });

    it('keeps the header visible while showing finalStep', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', label: 'First', component: FirstScreen},
                ]}
                initialContext={{name: 'initial'}}
                header={{icon: '⛁', eyebrow: 'Plugins', eyebrowDetail: 'test'}}
                finalStep={TestFinalStep}
            />
        );

        fireEvent.click(screen.getByText('Finish'));

        expect(screen.getByText('Plugins')).toBeInTheDocument();
        expect(screen.getByText('test')).toBeInTheDocument();
        expect(screen.getByText('Final screen')).toBeInTheDocument();
    });

    it('calls onClose (CloseDialog) when the finalStep close affordance is used', () => {
        const closeSpy = vi.spyOn(useDialog.getState(), 'CloseDialog');

        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', label: 'First', component: FirstScreen},
                ]}
                initialContext={{name: 'initial'}}
                finalStep={TestFinalStep}
            />
        );

        fireEvent.click(screen.getByText('Finish'));
        fireEvent.click(screen.getByText('Close final'));

        expect(closeSpy).toHaveBeenCalledTimes(1);
    });

    it('starts on the step given by initialStepIndex', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
                initialStepIndex={1}
            />
        );

        expect(screen.getByText('Second screen')).toBeInTheDocument();
        expect(screen.queryByText('First screen')).not.toBeInTheDocument();
    });

    it('shows the nextLabel of the current step on the primary button', () => {
        render(
            <StepsDialog<TestContext>
                steps={[
                    {name: 'first', nextLabel: 'Review plan', component: FirstScreen},
                    {name: 'second', component: SecondScreen},
                ]}
                initialContext={{name: 'initial'}}
            />
        );

        expect(screen.getByText('Review plan')).toBeInTheDocument();
        expect(screen.queryByText('Next')).not.toBeInTheDocument();
    });

    it('shows the confirmation instead of finishing when confirmFinish is provided', () => {
        const onFinish = vi.fn();

        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', component: FirstScreen}]}
                initialContext={{name: 'initial'}}
                onFinish={onFinish}
                confirmFinish={TestConfirmFinish}
            />
        );

        fireEvent.click(screen.getByText('Finish'));

        expect(screen.getByText('Confirm screen')).toBeInTheDocument();
        expect(screen.getByText('First screen')).not.toBeVisible();
        expect(onFinish).not.toHaveBeenCalled();
    });

    it('finishes when the confirmation is confirmed', () => {
        const onFinish = vi.fn();
        const closeSpy = vi.spyOn(useDialog.getState(), 'CloseDialog');

        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', component: FirstScreen}]}
                initialContext={{name: 'initial'}}
                onFinish={onFinish}
                confirmFinish={TestConfirmFinish}
            />
        );

        fireEvent.click(screen.getByText('Finish'));
        fireEvent.click(screen.getByText('Confirm'));

        expect(onFinish).toHaveBeenCalledWith({name: 'initial'});
        expect(closeSpy).toHaveBeenCalledTimes(1);
    });

    it('returns to the step when the confirmation is cancelled', () => {
        const onFinish = vi.fn();

        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', component: FirstScreen}]}
                initialContext={{name: 'initial'}}
                onFinish={onFinish}
                confirmFinish={TestConfirmFinish}
            />
        );

        fireEvent.click(screen.getByText('Finish'));
        fireEvent.click(screen.getByText('Keep editing'));

        expect(screen.getByText('First screen')).toBeInTheDocument();
        expect(onFinish).not.toHaveBeenCalled();
    });

    it('finishes directly when shouldConfirmFinish returns false', () => {
        const onFinish = vi.fn();

        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', component: FirstScreen}]}
                initialContext={{name: 'initial'}}
                onFinish={onFinish}
                confirmFinish={TestConfirmFinish}
                shouldConfirmFinish={() => false}
            />
        );

        fireEvent.click(screen.getByText('Finish'));

        expect(screen.queryByText('Confirm screen')).not.toBeInTheDocument();
        expect(onFinish).toHaveBeenCalledWith({name: 'initial'});
    });

    it('renders the railLabel in the stepper', () => {
        render(
            <StepsDialog<TestContext>
                steps={[{name: 'first', component: FirstScreen}]}
                initialContext={{name: 'initial'}}
                railLabel="Onboarding"
            />
        );

        expect(screen.getByText('Onboarding')).toBeInTheDocument();
        expect(screen.queryByText('Pipeline')).not.toBeInTheDocument();
    });
});
