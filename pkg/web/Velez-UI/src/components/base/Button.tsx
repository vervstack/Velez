import { Button as ChuresButton, type ButtonVariant } from '@vervstack/chures';
import cls from '@/components/base/Button.module.css';
import cn from 'classnames';

const VARIANT_MAP: Record<NonNullable<ButtonProps['variant']>, ButtonVariant> = {
    primary: 'primary',
    secondary: 'secondary',
    danger: 'danger',
    warn: 'secondary',
    ghost: 'ghost',
    tile: 'ghost',
};

interface ButtonProps {
    children?: React.ReactNode;
    /** @deprecated use children */
    title?: string;
    variant?: 'primary' | 'secondary' | 'danger' | 'warn' | 'ghost' | 'tile';
    onClick?: () => void;
    disabled?: boolean;
    /** @deprecated use disabled */
    isDisabled?: boolean;
    type?: 'button' | 'submit' | 'reset';
    leftIcon?: React.ReactNode;
    fullWidth?: boolean;
    sm?: boolean;
    borderless?: boolean;
    nopadding?: boolean
    size?: 'fill' | 'default' | 'action'
    className?: string

    tooltipContent?: string
    ariaLabel?: string
}

export default function Button(
    {
        children, title, variant = 'secondary', onClick,
        disabled, isDisabled, type = 'button', leftIcon, fullWidth,
        sm, borderless = false, nopadding = false, size = 'default',
        className, tooltipContent, ariaLabel
    }: ButtonProps) {
    const isOff = disabled ?? isDisabled;

    return (
        <ChuresButton
            variant={VARIANT_MAP[variant]}
            className={cn(
                cls.ButtonContainer,
                cls[variant],
                {
                    [cls.sm]: sm,
                    [cls.fullWidth]: fullWidth,
                    [cls.borderless]: borderless,
                    [cls.nopadding]: nopadding,
                    [cls.fill]: size == 'fill',
                    [cls.action]: size === 'action'
                },
                className,
            )}
            onClick={onClick}
            disabled={isOff}
            type={type}
            aria-label={ariaLabel}
            data-tooltip-id={tooltipContent ? 'root-tooltip' : undefined}
            data-tooltip-content={tooltipContent}
        >
            {leftIcon && <span className={cls.LeftIcon}>{leftIcon}</span>}
            {children ?? title}
        </ChuresButton>
    );
}
