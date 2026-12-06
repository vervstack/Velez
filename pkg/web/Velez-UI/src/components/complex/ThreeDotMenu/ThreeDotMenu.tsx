import { ReactNode, useState, useEffect, useRef } from 'react';
import cls from '@/components/complex/ThreeDotMenu/ThreeDotMenu.module.css';
import cn from 'classnames';

export interface MenuAction {
    label: string;
    icon: string;
    danger?: boolean;
    disabled?: boolean;
    content?: ReactNode;
    onClick?: () => void;
}

interface ThreeDotMenuProps {
    actions: MenuAction[];
    label?: string;
}

export default function ThreeDotMenu({ actions, label }: ThreeDotMenuProps) {
    const [open, setOpen] = useState(false);
    const ref = useRef<HTMLDivElement>(null);

    useEffect(function bindOutsideClick() {
        if (!open) return;

        function handleClickOutside(e: MouseEvent) {
            if (ref.current && !ref.current.contains(e.target as Node)) {
                setOpen(false);
            }
        }

        document.addEventListener('mousedown', handleClickOutside);
        return () => document.removeEventListener('mousedown', handleClickOutside);
    }, [open]);

    function handleTriggerClick(e: React.MouseEvent) {
        e.stopPropagation();
        setOpen(prev => !prev);
    }

    return (
        <div ref={ref} className={cls.ThreeDotMenuContainer}>
            <button
                className={cn(cls.trigger, { [cls.triggerOpen]: open, [cls.labelledTrigger]: label })}
                onClick={handleTriggerClick}
                aria-label={label || "Open menu"}
                aria-expanded={open}
            >
                {label || "···"}
            </button>

            {open && (
                <div className={cls.dropdown}>
                    {actions.map(function renderAction(action, i) {
                        function handleActionClick() {
                            setOpen(false);
                            action.onClick?.();
                        }

                        if (action.content) {
                            return <div key={i} onClick={() => setOpen(false)}>{action.content}</div>;
                        }

                        return (
                            <button
                                key={i}
                                className={cn(cls.action, { [cls.actionDanger]: action.danger })}
                                onClick={handleActionClick}
                                disabled={action.disabled}
                            >
                                <span className={cls.actionIcon}>{action.icon}</span>
                                {action.label}
                            </button>
                        );
                    })}
                </div>
            )}
        </div>
    );
}
