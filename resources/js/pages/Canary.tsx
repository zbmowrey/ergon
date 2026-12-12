// Canary D3-page-imports-page (docs/09-repo-guard-rails.md section 10): a page imports a page.
// This pull request is closed, never merged.
import Welcome from './Welcome';

export default function Canary() {
    return <Welcome laravelVersion="canary" />;
}
