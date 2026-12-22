// panelVersion is the panel's version, which the server tells a public
// demo only (Config.DemoAccounts).
export const panelVersion = document.getElementById('admin')?.dataset.version;

// PanelVersion says which version a demo runs, with what is new in it.
export function PanelVersion({ role, className = '' }: { role?: 'menuitem'; className?: string }) {
    if (!panelVersion) return null;
    return (
        <a role={role} href="https://tungstengo.com/changelog/" target="_blank" rel="noopener" className={`text-xs text-ink-muted hover:text-ink ${className}`}>
            <bdi>Tungsten {panelVersion}</bdi>
        </a>
    );
}
