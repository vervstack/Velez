import { Input as ChuresInput } from "@vervstack/chures";
import cn from "classnames";

import cls from "@/components/base/Input.module.css";

import InfoMark from "@/assets/icons/InfoMark.svg";

export interface StyleProps {
    borderless?: boolean
}

export interface InputProps {
    label?: string;
    inputValue: string | null;
    onChange?: (v: string) => void;

    onLeave?: (val: string) => void

    style?: StyleProps

    disabled?: boolean

    hint?: string

    placeholder?: string

    error?: string

    type?: string

    autoComplete?: string
}

type ChuresInputType = 'text' | 'password' | 'email' | 'number';

function normalizeInputType(type?: string): ChuresInputType {
    if (type === 'password' || type === 'email' || type === 'number') {
        return type;
    }
    return 'text';
}

export default function Input({
    label,
    onChange,
    inputValue,
    style,
    onLeave,
    disabled,
    hint,
    placeholder,
    error,
    type = 'text',
    autoComplete,
}: InputProps) {
    const isDisabled = (onChange === undefined && onLeave === undefined) || disabled;

    return (
        <div
            className={cn(cls.InputContainer, {
                [cls.Borderless]: style?.borderless,
                [cls.Disabled]: isDisabled,
                [cls.HasError]: Boolean(error),
            })}
        >
            <ChuresInput
                value={inputValue ?? ''}
                setValue={(v) => onChange?.(v)}
                label={label}
                type={normalizeInputType(type)}
                disabled={isDisabled}
                placeholder={placeholder}
                autoComplete={autoComplete}
                onBlur={(e) => onLeave?.(e.currentTarget.value)}
                aria-invalid={error ? true : undefined}
                className={cls.ChuresField}
                inputClassName={cn(cls.input, {
                    [cls.Disabled]: isDisabled,
                })}
                endIcon={
                    hint ? (
                        <img
                            className={cls.Hint}
                            src={InfoMark}
                            alt="?"
                            data-tooltip-id="root-tooltip"
                            data-tooltip-content={hint}
                            data-tooltip-place="top"
                        />
                    ) : undefined
                }
            />
            {error && <span className={cls.Error} role="alert">{error}</span>}
        </div>
    );
}
