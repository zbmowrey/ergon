// Front-end dependency rules (D3, docs/09-repo-guard-rails.md section 3; docs/01-architecture.md
// section 4): pages may import components and lib, never another page; nothing imports from
// pages/ (the app resolves pages by name); no cycles. In v1 the browser does not call /api
// (AR-05), so there is no generated API client to fence.
//
// `just d3` runs this and refuses a run that did not read every source file: a dependency-cruiser
// that cannot use the installed TypeScript cruises 0 modules and still exits 0 (decision PW-2a).
// The tsconfig is named by absolute path so the canaries under testdata/canaries/D3/ are cruised
// from their own directory with the same rules and options.
const path = require('node:path');

/** @type {import('dependency-cruiser').IConfiguration} */
module.exports = {
    forbidden: [
        {
            name: 'D3-no-cycles',
            comment: 'No import cycles in the front end.',
            severity: 'error',
            from: {},
            to: { circular: true },
        },
        {
            name: 'D3-page-imports-page',
            comment: 'A page never imports another page; share code through components/ or lib/.',
            severity: 'error',
            from: { path: '^resources/js/pages/' },
            to: { path: '^resources/js/pages/' },
        },
        {
            name: 'D3-imports-from-pages',
            comment: 'Nothing imports from pages/; the app resolves pages by name.',
            severity: 'error',
            from: { pathNot: '^resources/js/pages/' },
            to: { path: '^resources/js/pages/' },
        },
    ],
    options: {
        doNotFollow: { path: 'node_modules' },
        tsConfig: { fileName: path.join(__dirname, 'tsconfig.json') },
        tsPreCompilationDeps: true,
        enhancedResolveOptions: {
            exportsFields: ['exports'],
            conditionNames: ['import', 'require', 'node', 'default'],
        },
    },
};
