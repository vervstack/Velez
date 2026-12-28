import {afterEach} from 'vitest';
import {cleanup} from '@testing-library/react';

import '@testing-library/jest-dom/vitest';

if (typeof globalThis.ResizeObserver === 'undefined') {
    globalThis.ResizeObserver = class {
        observe() {}
        unobserve() {}
        disconnect() {}
    } as unknown as typeof ResizeObserver;
}

afterEach(() => {
    cleanup();
});
