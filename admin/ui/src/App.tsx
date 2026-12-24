import { useQuery } from '@tanstack/react-query';
import { ChartColumn, ChevronsUpDown, CircleCheck, History, Settings, LayoutDashboard, LoaderCircle, Search, ShieldCheck } from 'lucide-react';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';

import { ActivityPage } from './Activity';
import { Bell } from './Bell';
import { BrandMark } from './Brand';
import { ProfilePage, SettingsPage } from './Pages';
import { AppearancePage } from './AppearancePage';
import { DashboardsPage } from './DashboardsPage';
import { forgetMissingTheme } from './theme';
import { RecordLinks } from './cells';
import { setHost } from './extensions';
import { upFrom } from './up';
import { setContentLocales } from './contentLocale';
import { ApiError, fetchSchema, fetchTotals, pressBanner, switchTenant, type Banner, type PageSpec, type ResourceSchema, type Tenant } from './api';
import { CustomPage } from './CustomPage';
import { CommandPalette, usePaletteHotkey } from './CommandPalette';
import { ShortcutsDialog, useShortcuts } from './Shortcuts';
import { locale, t } from './i18n';
import { Dashboard } from './Dashboard';
import { iconFor } from './icons';
import { LoginPage } from './Login';
import { listed, phoneMenu } from './listed';
import { ForgotPasswordPage, ResetPasswordPage } from './PasswordPages';
import { RecordForm } from './RecordForm';
import { RolesPage } from './RolesPage';
import { SecurityPage } from './SecurityPage';
import { PageTitle } from './PageTitle';
import { RecordView } from './RecordView';
import { ResourceList } from './ResourceList';
import { RevealDialog } from './Reveal';
import { useLocation } from './router';
import { UserMenu } from './UserMenu';

export function App({ path, brand }: { path: string; brand: string }) {
    const [url, navigate] = useLocation();
    const resetToken = url.pathname.startsWith(`${path}/reset-password/`) ? decodeURIComponent(url.pathname.slice(path.length + 16)) : undefined;
    const onForgot = url.pathname === `${path}/forgot-password`;
    const onLogin = url.pathname === `${path}/login` || onForgot || resetToken !== undefined;
    const schema = useQuery({ queryKey: ['schema'], queryFn: () => fetchSchema(path), enabled: !onLogin });
    const [toast, setToast] = useState<{ id: number; message: string }>();
    const [palette, setPalette] = useState(false);
    const content = useRef<HTMLElement>(null);
    usePaletteHotkey(useCallback(() => setPalette(true), []));
    // Menu counts are the dashboard's totals without its rows. The key sits
    // under 'dashboard', so whatever refreshes the dashboard after a write
    // refreshes them too.
    const counts = useQuery({ queryKey: ['dashboard', 'totals'], queryFn: () => fetchTotals(path), enabled: !onLogin && schema.isSuccess });
    const countOf = (slug: string) => counts.data?.resources.find((r) => r.slug === slug)?.total;

    useEffect(() => {
        if (!toast) return;
        const timer = setTimeout(() => setToast(undefined), 3000);
        return () => clearTimeout(timer);
    }, [toast]);
    const notify = (message: string) => setToast({ id: Date.now(), message });
    // A plugin's script moves between pages and shows notices as the panel does.
    useEffect(() => setHost({ navigate, notify: (message) => setToast({ id: Date.now(), message }) }), [navigate]);

    const contentLocales = schema.data?.locales?.join(',');
    useEffect(() => {
        if (contentLocales) setContentLocales(contentLocales.split(','));
    }, [contentLocales]);
    const themeNames = schema.data?.themes?.map((x) => x.name).join(',');
    useEffect(() => {
        if (themeNames) forgetMissingTheme(themeNames.split(','));
    }, [themeNames]);

    const resources = schema.data?.resources ?? [];
    const route = routeFrom(url.pathname, path);
    const activityPage = url.pathname === `${path}/activity`;
    const profilePage = url.pathname === `${path}/profile`;
    const settingsPage = url.pathname === `${path}/settings`;
    const rolesPage = url.pathname === `${path}/roles`;
    const securityPage = url.pathname === `${path}/security`;
    const appearancePage = url.pathname === `${path}/appearance`;
    const dashboardsPage = url.pathname === `${path}/dashboards` || url.pathname.startsWith(`${path}/dashboards/`);
    const dashboardID = url.pathname.startsWith(`${path}/dashboards/`) ? decodeURIComponent(url.pathname.slice(path.length + 12)) : undefined;
    const pages = schema.data?.pages ?? [];
    const pageSlug = url.pathname.startsWith(`${path}/p/`) ? decodeURIComponent(url.pathname.slice(path.length + 3).split('/')[0]) : undefined;
    const customPage = pageSlug !== undefined;
    const ownPage = activityPage || profilePage || settingsPage || customPage || rolesPage || securityPage || appearancePage || dashboardsPage;
    const rest = url.pathname.slice(path.length);
    const home = (rest === '' || rest === '/') && !ownPage;
    // An address the panel does not know, or a page of its own this user
    // does not have (Roles for a role that may not edit them), says so
    // instead of showing the dashboard or nothing.
    // (With resources, the resource check below already answers it.)
    const unknown = schema.isSuccess && !ownPage && !home && route.slug === '' && resources.length === 0 && pages.length > 0;
    const ownMissing = schema.isSuccess && ((profilePage && !schema.data.profile) || (settingsPage && !schema.data.settings) || (rolesPage && !schema.data.roles) || (securityPage && !schema.data.two_factor) || (dashboardsPage && !schema.data.dashboards) || (activityPage && !schema.data.activity));
    const current = resources.find((r) => r.slug === route.slug);
    // /r/{slug}/create and /r/{slug}/{id}/edit are forms, as in Laravel; /r/{slug}/{id} is the detail page.
    const formPage = route.record === 'create' || route.action === 'edit';
    const editable = !!current && current.form.length > 0 && (route.record === 'create' ? current.can.create : current.can.update);

    const [help, setHelp] = useState(false);
    const listPage = !!current && route.record === undefined;
    const canCreate = !!current && current.form.length > 0 && current.can.create;
    useShortcuts(useMemo(() => ({
        help: () => setHelp(true),
        dashboard: () => navigate(path || '/'),
        create: listPage && canCreate && !url.searchParams.get('trashed') ? () => navigate(`${path}/r/${current!.slug}/create`) : undefined,
    }), [listPage, canCreate, current, path, navigate, url]));

    // A related record's name links to it, when its resource is one this
    // user sees at all.
    const recordLinks = useMemo(() => ({
        to: (slug: string, id: string) => (schema.data?.resources.some((r) => r.slug === slug) ? `${path}/r/${slug}/${id}` : undefined),
        go: (href: string) => navigate(href),
    }), [schema.data, path, navigate]);

    const go = (to: string) => (e: React.MouseEvent) => {
        if (e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
        e.preventDefault();
        navigate(to);
    };

    if (onForgot) return <ForgotPasswordPage path={path} brand={brand} />;
    if (resetToken !== undefined) return <ResetPasswordPage path={path} brand={brand} token={resetToken} />;
    if (onLogin) return <LoginPage path={path} brand={brand} />;

    return (
        <RecordLinks value={recordLinks}>
            <div className="flex h-full">
                {/* Past the menu, for those who come by keyboard: shown once Tab reaches it. */}
                <a
                    href="#content"
                    onClick={(e) => {
                        e.preventDefault();
                        (content.current?.querySelector('h1') ?? content.current)?.focus();
                    }}
                    className="sr-only focus:not-sr-only focus:fixed focus:start-3 focus:top-3 focus:z-50 focus:rounded-md focus:bg-ink focus:px-3.5 focus:py-2 focus:text-sm focus:font-medium focus:text-canvas focus:shadow-pop"
                >
                    {t.skipToContent}
                </a>
                <aside className="adm-sidebar flex w-60 shrink-0 flex-col border-e border-line bg-sidebar max-md:hidden">
                    <div className="flex h-14 items-center gap-2 pe-3 ps-4">
                        <a href={path || '/'} onClick={go(path || '/')} className="flex min-w-0 flex-1 items-center gap-2.5">
                            <BrandMark brand={schema.data?.brand ?? brand} />
                            <span className="truncate text-[15px] font-semibold tracking-tight">{schema.data?.brand ?? brand}</span>
                        </a>
                        {schema.data?.notifications && <Bell path={path} navigate={navigate} />}
                    </div>
                    {schema.data?.tenant && schema.data.tenants && <TenantPicker path={path} tenant={schema.data.tenant} tenants={schema.data.tenants} label={schema.data.tenant_label} />}
                    <div className="px-3 pt-3">
                        <button
                            type="button"
                            onClick={() => setPalette(true)}
                            className="flex h-9 w-full items-center gap-2.5 rounded-md border border-line bg-surface px-2.5 text-sm text-ink-faint shadow-card transition-colors hover:border-line-strong hover:text-ink-muted"
                        >
                            <Search className="size-4" strokeWidth={1.75} />
                            {t.searchShort}
                            <kbd className="ms-auto rounded border border-line bg-surface-sunken px-1.5 font-sans text-[11px] text-ink-muted">{navigator.platform.startsWith('Mac') ? '⌘K' : 'Ctrl K'}</kbd>
                        </button>
                    </div>
                    <nav aria-label={t.menu} className="adm-menu flex min-h-0 flex-1 flex-col gap-0.5 overflow-y-auto p-3 *:shrink-0">
                        <a
                            href={path || '/'}
                            onClick={go(path || '/')}
                            aria-current={home ? 'page' : undefined}
                            className={`mb-2 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors ${
                                home ? 'bg-surface font-medium text-ink shadow-lift' : 'text-ink-muted hover:bg-ink/[0.045] hover:text-ink'
                            }`}
                        >
                            <LayoutDashboard className={`size-4 ${home ? 'text-accent' : 'text-ink-faint'}`} strokeWidth={1.75} />
                            {t.dashboard}
                        </a>
                        {schema.data?.activity && (
                            <a
                                href={`${path}/activity`}
                                onClick={go(`${path}/activity`)}
                                aria-current={activityPage ? 'page' : undefined}
                                className={`-mt-1.5 mb-2 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors ${
                                    activityPage ? 'bg-surface font-medium text-ink shadow-lift' : 'text-ink-muted hover:bg-ink/[0.045] hover:text-ink'
                                }`}
                            >
                                <History className={`size-4 ${activityPage ? 'text-accent' : 'text-ink-faint'}`} strokeWidth={1.75} />
                                {t.activity}
                            </a>
                        )}
                        {schema.data?.dashboards && (
                            <a
                                href={`${path}/dashboards`}
                                onClick={go(`${path}/dashboards`)}
                                aria-current={dashboardsPage ? 'page' : undefined}
                                className={`-mt-1.5 mb-2 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors ${
                                    dashboardsPage ? 'bg-surface font-medium text-ink shadow-lift' : 'text-ink-muted hover:bg-ink/[0.045] hover:text-ink'
                                }`}
                            >
                                <ChartColumn className={`size-4 ${dashboardsPage ? 'text-accent' : 'text-ink-faint'}`} strokeWidth={1.75} />
                                {t.dashboardsTitle}
                            </a>
                        )}
                        {schema.data?.settings && (
                            <a
                                href={`${path}/settings`}
                                onClick={go(`${path}/settings`)}
                                aria-current={settingsPage ? 'page' : undefined}
                                className={`-mt-1.5 mb-2 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors ${
                                    settingsPage ? 'bg-surface font-medium text-ink shadow-lift' : 'text-ink-muted hover:bg-ink/[0.045] hover:text-ink'
                                }`}
                            >
                                <Settings className={`size-4 ${settingsPage ? 'text-accent' : 'text-ink-faint'}`} strokeWidth={1.75} />
                                {t.settings}
                            </a>
                        )}
                        {schema.data?.roles && (
                            <a
                                href={`${path}/roles`}
                                onClick={go(`${path}/roles`)}
                                aria-current={rolesPage ? 'page' : undefined}
                                className={`-mt-1.5 mb-2 flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors ${
                                    rolesPage ? 'bg-surface font-medium text-ink shadow-lift' : 'text-ink-muted hover:bg-ink/[0.045] hover:text-ink'
                                }`}
                            >
                                <ShieldCheck className={`size-4 ${rolesPage ? 'text-accent' : 'text-ink-faint'}`} strokeWidth={1.75} />
                                {t.roles}
                            </a>
                        )}
                        {groupsOf<ResourceSchema | PageSpec>([...listed(resources), ...pages]).map(([group, items]) => (
                            <div key={group} className={group ? 'mt-3' : ''}>
                                {group && <p className="px-2.5 pb-1.5 text-[11px] font-semibold tracking-[0.06em] text-ink-faint uppercase">{group}</p>}
                                {items.map((item) =>
                                    'table' in item ? (
                                        <MenuLink key={item.slug} label={item.label} icon={item.icon} count={countOf(item.slug)} href={`${path}/r/${item.slug}`} active={item === current} onClick={go(`${path}/r/${item.slug}`)} />
                                    ) : (
                                        <MenuLink key={`p/${item.slug}`} label={item.label} icon={item.icon} href={`${path}/p/${item.slug}`} active={item.slug === pageSlug} onClick={go(`${path}/p/${item.slug}`)} />
                                    ),
                                )}
                            </div>
                        ))}
                    </nav>
                    <div className="border-t border-line/70 p-3">
                        <UserMenu path={path} onShortcuts={() => setHelp(true)} onAppearance={() => navigate(`${path}/appearance`)} onProfile={schema.data?.profile ? () => navigate(`${path}/profile`) : undefined} onSecurity={schema.data?.two_factor ? () => navigate(`${path}/security`) : undefined} />
                    </div>
                </aside>

                <main ref={content} id="content" tabIndex={-1} className="adm-main flex min-w-0 flex-1 flex-col overflow-hidden">
                    <MobileMenu brand={schema.data?.brand ?? brand} resources={resources} current={current} path={path} navigate={navigate} bell={!!schema.data?.notifications} profile={!!schema.data?.profile} security={!!schema.data?.two_factor} activity={!!schema.data?.activity} dashboards={!!schema.data?.dashboards} settings={!!schema.data?.settings} roles={!!schema.data?.roles} pages={pages} page={url.pathname} onSearch={() => setPalette(true)} />
                    {schema.data?.tenant && schema.data.tenants && <TenantPicker compact path={path} tenant={schema.data.tenant} tenants={schema.data.tenants} label={schema.data.tenant_label} />}
                    {schema.data?.banners?.map((b, i) => <BannerBar key={i} banner={b} notify={notify} />)}
                    {schema.isPending && <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>}
                    {schema.isError && schema.error instanceof ApiError && (schema.error.data.banners as Banner[] | undefined)?.map((b, i) => <BannerBar key={i} banner={b} notify={notify} />)}
                    {schema.isError && <ErrorState error={schema.error} onRetry={() => schema.refetch()} />}
                    {schema.isSuccess && customPage && pages.some((p) => p.slug === pageSlug) && <CustomPage key={pageSlug} path={path} slug={pageSlug!} notify={notify} />}
                    {schema.isSuccess && customPage && !pages.some((p) => p.slug === pageSlug) && <NotFound path={path} go={go} />}
                    {schema.isSuccess && resources.length === 0 && pages.length === 0 && !home && <Centered><p className="text-ink-muted">{t.noResources}</p></Centered>}
                    {schema.isSuccess && home && (
                        <Dashboard path={path} resources={resources} go={go} />
                    )}
                    {schema.isSuccess && activityPage && <ActivityPage path={path} resources={resources} go={go} />}
                    {schema.isSuccess && profilePage && schema.data.profile && <ProfilePage path={path} notify={notify} />}
                    {schema.isSuccess && settingsPage && schema.data.settings && <SettingsPage path={path} notify={notify} />}
                    {schema.isSuccess && rolesPage && schema.data.roles && <RolesPage path={path} notify={notify} />}
                    {schema.isSuccess && securityPage && schema.data.two_factor && <SecurityPage path={path} notify={notify} />}
                    {schema.isSuccess && appearancePage && <AppearancePage themes={schema.data.themes ?? []} />}
                    {schema.isSuccess && dashboardsPage && schema.data.dashboards && <DashboardsPage key={dashboardID ?? 'list'} path={path} id={dashboardID} navigate={navigate} notify={notify} />}
                    {schema.isSuccess && resources.length > 0 && !home && !ownPage && !current && <NotFound path={path} go={go} />}
                    {current && route.record === undefined && (
                        <ResourceList key={current.slug} path={path} resource={current} url={url} navigate={navigate} notify={notify} savedViews={!!schema.data?.saved_views} />
                    )}
                    {current && route.record !== undefined && !formPage && (
                        <RecordView
                            key={`${current.slug}/${route.record}`}
                            path={path}
                            resources={resources}
                            resource={current}
                            id={route.record}
                            url={url}
                            navigate={navigate}
                            notify={notify}
                            history={!!schema.data?.activity}
                        />
                    )}
                    {current && formPage && editable && (
                        <RecordForm
                            key={`${current.slug}/${route.record}/${route.action ?? ''}`}
                            path={path}
                            resource={current}
                            id={route.record === 'create' ? undefined : route.record}
                            navigate={navigate}
                            notify={notify}
                        />
                    )}
                    {current && formPage && !editable && <NotFound path={path} go={go} />}
                    {(unknown || ownMissing) && <NotFound path={path} go={go} />}
                </main>

                <ShortcutsDialog open={help} onClose={() => setHelp(false)} />
                <CommandPalette open={palette} onClose={() => setPalette(false)} path={path} resources={resources} navigate={navigate} />

                <RevealDialog />

                <div aria-live="polite" className="pointer-events-none fixed end-6 bottom-6 z-30">
                    {toast && (
                        <p key={toast.id} className="flex animate-rise items-center gap-2.5 rounded-lg bg-ink py-2.5 pe-4 ps-3 text-sm font-medium text-canvas shadow-pop">
                            <CircleCheck className="size-4 text-positive-on-ink" />
                            {toast.message}
                        </p>
                    )}
                </div>
            </div>
        </RecordLinks>
    );
}

// groupsOf keeps the menu order and puts ungrouped entries first.
function groupsOf<T extends { group?: string }>(items: T[]): [string, T[]][] {
    const out = new Map<string, T[]>([['', []]]);
    for (const r of items) {
        const g = r.group ?? '';
        if (!out.has(g)) out.set(g, []);
        out.get(g)!.push(r);
    }
    return [...out].filter(([, items]) => items.length > 0);
}

const compact = new Intl.NumberFormat(locale, { notation: 'compact' });

function MenuLink({ label, icon, count, href, active, onClick }: { label: string; icon?: string; count?: number; href: string; active: boolean; onClick: (e: React.MouseEvent) => void }) {
    const Icon = iconFor(icon);
    return (
        <a
            href={href}
            onClick={onClick}
            aria-current={active ? 'page' : undefined}
            className={`flex h-9 items-center gap-2.5 rounded-md px-2.5 text-sm transition-colors ${
                active ? 'bg-surface font-medium text-ink shadow-lift' : 'text-ink-muted hover:bg-ink/[0.045] hover:text-ink'
            }`}
        >
            <Icon className={`size-4 ${active ? 'text-accent' : 'text-ink-faint'}`} strokeWidth={1.75} />
            <span className="truncate">{label}</span>
            {count !== undefined && <span className="ms-auto text-xs tabular-nums text-ink-faint">{compact.format(count)}</span>}
        </a>
    );
}

// MobileMenu replaces the sidebar on narrow screens: the brand, then one
// picker for every page.
function MobileMenu({ brand, resources, current, path, navigate, bell, profile, security, activity, dashboards, settings, roles, pages, page, onSearch }: {
    brand: string;
    onSearch: () => void;
    resources: ResourceSchema[];
    current?: ResourceSchema;
    path: string;
    navigate: (to: string) => void;
    bell: boolean;
    profile: boolean;
    security: boolean;
    activity: boolean;
    dashboards: boolean;
    settings: boolean;
    roles: boolean;
    pages: PageSpec[];
    page: string;
}) {
    const own = page === `${path}/activity` ? 'activity' : page.startsWith(`${path}/dashboards`) ? 'dashboards' : page === `${path}/settings` ? 'settings' : page === `${path}/roles` ? 'roles' : page.startsWith(`${path}/p/`) ? page.slice(path.length + 1) : '';
    return (
        <div className="flex items-center gap-3 border-b border-line bg-surface px-4 py-2.5 md:hidden">
            <BrandMark brand={brand} />
            <label className="sr-only" htmlFor="mobile-menu">{t.menu}</label>
            <div className="relative min-w-0 flex-1">
                <select
                    id="mobile-menu"
                    className="h-9 w-full rounded-md border border-line-strong bg-surface pe-9 ps-3 text-sm font-medium"
                    value={current?.slug ?? (own ? `#${own}` : '')}
                    onChange={(e) => navigate(e.target.value.startsWith('#') ? `${path}/${e.target.value.slice(1)}` : e.target.value ? `${path}/r/${e.target.value}` : path)}
                >
                    <option value="">{t.dashboard}</option>
                    {activity && <option value="#activity">{t.activity}</option>}
                    {dashboards && <option value="#dashboards">{t.dashboardsTitle}</option>}
                    {settings && <option value="#settings">{t.settings}</option>}
                    {roles && <option value="#roles">{t.roles}</option>}
                    {phoneMenu(resources, current).map((r) => <option key={r.slug} value={r.slug}>{r.label}</option>)}
                    {pages.map((p) => <option key={`p/${p.slug}`} value={`#p/${p.slug}`}>{p.label}</option>)}
                </select>
                <ChevronsUpDown className="pointer-events-none absolute top-1/2 end-3 size-4 -translate-y-1/2 text-ink-faint" />
            </div>
            {/* The search Ctrl+K opens, for a phone that has no keyboard to press it. */}
            <button type="button" onClick={onSearch} aria-label={t.search} title={t.search} className="grid size-9 shrink-0 place-items-center rounded-md text-ink-muted hover:bg-surface-sunken hover:text-ink">
                <Search className="size-[18px]" />
            </button>
            {bell && <Bell path={path} navigate={navigate} align="right" />}
            <UserMenu path={path} compact onAppearance={() => navigate(`${path}/appearance`)} onProfile={profile ? () => navigate(`${path}/profile`) : undefined} onSecurity={security ? () => navigate(`${path}/security`) : undefined} />
        </div>
    );
}

// TenantPicker switches the workspace; the whole panel reloads in it, so no
// list or count of the previous one lingers in a cache.
function TenantPicker({ path, tenant, tenants, label, compact }: { path: string; tenant: Tenant; tenants: Tenant[]; label?: string; compact?: boolean }) {
    const [busy, setBusy] = useState(false);
    if (tenants.length < 2 && compact) return null;
    return (
        <div className={compact ? 'border-b border-line bg-surface px-4 py-2 md:hidden' : 'px-3 pt-1'}>
            <label htmlFor={compact ? 'tenant-mobile' : 'tenant'} className={compact ? 'sr-only' : 'px-1 text-[11px] font-semibold tracking-[0.06em] text-ink-faint uppercase'}>{label || t.tenant}</label>
            <div className={compact ? 'relative' : 'relative mt-1'}>
                <select
                    id={compact ? 'tenant-mobile' : 'tenant'}
                    value={String(tenant.id)}
                    disabled={busy || tenants.length < 2}
                    onChange={async (e) => {
                        setBusy(true);
                        const res = await switchTenant(path, tenants.find((x) => String(x.id) === e.target.value)!.id);
                        window.location.assign(res.redirect);
                    }}
                    className="h-9 w-full appearance-none rounded-md border border-line bg-surface pe-8 ps-2.5 text-sm font-medium shadow-card disabled:opacity-100"
                >
                    {tenants.map((x) => <option key={String(x.id)} value={String(x.id)}>{x.name}</option>)}
                </select>
                {tenants.length > 1 && <ChevronsUpDown className="pointer-events-none absolute top-1/2 end-2.5 size-4 -translate-y-1/2 text-ink-faint" />}
            </div>
        </div>
    );
}

// BannerBar is a plugin's line above the page, such as "You are signed in
// as Ada", with its button when it has one.
function BannerBar({ banner, notify }: { banner: Banner; notify: (message: string) => void }) {
    const [busy, setBusy] = useState(false);
    const press = async () => {
        if (!banner.post) return;
        setBusy(true);
        try {
            const res = await pressBanner(banner.post);
            if (res.redirect) window.location.assign(res.redirect);
            else window.location.reload();
        } catch (err) {
            setBusy(false);
            notify(err instanceof Error ? err.message : String(err));
        }
    };
    return (
        <div role="status" className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-warning/40 bg-warning-soft px-4 py-2 text-sm text-ink sm:px-6">
            <span>{banner.text}</span>
            {banner.button && banner.post && (
                <button type="button" onClick={press} disabled={busy} className="inline-flex h-8 items-center gap-2 rounded-md border border-line-strong bg-surface px-3 text-sm font-medium text-ink hover:bg-surface-sunken disabled:opacity-60">
                    {busy && <LoaderCircle className="size-4 animate-spin" />}
                    {banner.button}
                </button>
            )}
        </div>
    );
}

export function Centered({ children }: { children: React.ReactNode }) {
    return <div className="grid flex-1 place-items-center p-8 text-center">{children}</div>;
}

export function ErrorState({ error, onRetry }: { error: Error; onRetry: () => void }) {
    const forbidden = error instanceof ApiError && error.status === 403;
    // A record that is gone is not a failure to retry.
    if (error instanceof ApiError && error.status === 404) {
        return (
            <Centered>
                <div className="max-w-sm">
                    <p className="font-medium">{t.gone}</p>
                    {/* Its list, not the browser's history: a record opened in a new tab has none. */}
                    <a href={upFrom(location.pathname)} className="mt-4 inline-flex h-9 items-center rounded-md border border-line-strong bg-surface px-3 text-sm font-medium hover:bg-surface-sunken">
                        {location.pathname.includes('/r/') ? t.backToList : t.toDashboard}
                    </a>
                </div>
            </Centered>
        );
    }
    return (
        <Centered>
            <div className="max-w-sm">
                <p className="font-medium">{forbidden ? t.forbidden : t.loadFailed}</p>
                {!forbidden && <p className="mt-1 text-sm text-ink-muted">{error.message}</p>}
                {!forbidden && (
                    <button onClick={onRetry} className="mt-4 h-9 rounded-md border border-line-strong bg-surface px-3 text-sm font-medium hover:bg-surface-sunken">
                        {t.retry}
                    </button>
                )}
            </div>
        </Centered>
    );
}

// NotFound is the page for an address the panel has nothing at, with the
// way back to its dashboard.
function NotFound({ path, go }: { path: string; go: (to: string) => (e: React.MouseEvent) => void }) {
    return (
        <Centered>
            <div className="max-w-sm">
                <PageTitle className="text-base font-medium">{t.notFound}</PageTitle>
                <a href={path} onClick={go(path)} className="mt-4 inline-flex h-9 items-center rounded-md border border-line-strong bg-surface px-3 text-sm font-medium hover:bg-surface-sunken">
                    {t.toDashboard}
                </a>
            </div>
        </Centered>
    );
}

// routeFrom reads /r/{slug}, /r/{slug}/create, /r/{slug}/{id} and /r/{slug}/{id}/edit.
function routeFrom(pathname: string, base: string): { slug: string; record?: string; action?: string } {
    const rest = pathname.startsWith(base) ? pathname.slice(base.length) : '';
    const match = rest.match(/^\/r\/([^/]+)(?:\/([^/]+))?(?:\/([^/]+))?/);
    if (!match) return { slug: '' };
    return {
        slug: decodeURIComponent(match[1]),
        record: match[2] ? decodeURIComponent(match[2]) : undefined,
        action: match[3] ? decodeURIComponent(match[3]) : undefined,
    };
}
