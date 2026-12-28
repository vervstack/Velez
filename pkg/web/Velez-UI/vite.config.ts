import {fileURLToPath, URL} from 'node:url'

import {defineConfig, loadEnv} from 'vite'
import react from '@vitejs/plugin-react'

export default ({mode}: { mode: string }) => {
    const env = loadEnv(mode, process.cwd(), '');
    process.env = {...process.env, ...env};
    const proxyTarget = env.VITE_VELEZ_PROXY_TARGET || 'http://localhost:53890';

    return defineConfig({
        base: '/',
        plugins: [react()],
        server: {
            proxy: {
                '/api': {
                    target: proxyTarget,
                    changeOrigin: true,
                },
            },
        },

        build: {
            rollupOptions: {
                output: {
                    manualChunks(id) {
                        if (id.includes('node_modules')) {
                            if (id.includes('react-dom') || id.includes('react-router')) {
                                return 'vendor-react';
                            }
                            if (id.includes('@tanstack')) {
                                return 'vendor-query';
                            }
                            return 'vendor';
                        }
                    },
                },
            },
        },

        resolve: {
            alias: {
                '@': fileURLToPath(new URL('./src', import.meta.url)),
            },
        },
    });
}
