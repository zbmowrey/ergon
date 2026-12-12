import inertia from '@inertiajs/vite';
import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import laravel from 'laravel-vite-plugin';
import { defineConfig, lazyPlugins } from 'vite-plus';

export default defineConfig({
    lint: {
        ignorePatterns: ['public/**', 'bootstrap/ssr/**', 'storage/**', 'tools/**'],
        // T1 (03#6): a committed skipped or focused test fails the lint. The vitest plugin joins
        // oxlint's default plugins.
        plugins: ['eslint', 'typescript', 'unicorn', 'oxc', 'react', 'vitest'],
        rules: {
            'vitest/no-disabled-tests': 'error',
            'vitest/no-focused-tests': 'error',
        },
        options: { denyWarnings: true, typeAware: true, typeCheck: true },
    },
    fmt: {
        printWidth: 120,
        tabWidth: 4,
        singleQuote: true,
        // The formatter owns the front end; the repository's other files keep their own style.
        ignorePatterns: [
            '**/*.md',
            'resources/views/**',
            'docs/**',
            '.github/**',
            'tools/**',
            '*.yml',
            '*.yaml',
            'package.json',
            'commitlint.config.js',
            // Written by release-please on every release PR, in its own style.
            '.release-please-manifest.json',
        ],
    },
    plugins: lazyPlugins(() => [
        laravel({
            input: ['resources/css/app.css', 'resources/js/app.tsx'],
            refresh: false,
            detectTls: false,
        }),
        inertia(),
        react(),
        tailwindcss(),
    ]),
    // T1 (03#6): tests run in shuffled order, a focused test fails the run, and every test must
    // assert. No test file exists yet; the first view logic brings its own (S-16, phase 5).
    test: {
        include: ['resources/js/**/*.test.{ts,tsx}'],
        allowOnly: false,
        sequence: { shuffle: true },
        expect: { requireAssertions: true },
        passWithNoTests: true,
    },
    server: {
        host: 'localhost',
        watch: { ignored: ['**/storage/**'] },
    },
});
