// Types and fetchers for the panel's JSON API (see admin/http.go).

import { askAgain, changeSession, read } from './reads';
import { t } from './i18n';
import { setParent, type ParentRef } from './parent';
import { wording } from './wording';

export interface ColumnSpec {
    type: 'text' | 'number' | 'money' | 'media' | 'badge' | 'boolean' | 'toggle' | 'date' | 'relation' | 'image' | 'tags' | 'color' | 'markdown' | 'belongs_to_many' | 'key_value' | 'rich_text' | 'section' | 'repeater';
    // currency is a Money column's ISO 4217 code.
    currency?: string;
    // whole shows a Money column in whole amounts: "€25,000".
    whole?: boolean;
    // tones colour a Badge's values by meaning: neutral, accent, positive,
    // warning or danger.
    tones?: Record<string, 'neutral' | 'accent' | 'positive' | 'warning' | 'danger'>;
    // editable columns are changed in the table, through the form field of
    // the same name.
    editable?: boolean;
    name: string;
    // component is the app's registered column component, if any.
    component?: string;
    label: string;
    help?: string;
    columns?: number;
    span?: number;
    sortable?: boolean;
    searchable?: boolean;
    map?: Record<string, string>;
    since?: boolean;
    summary?: ('sum' | 'avg')[];
    resource?: string;
    display?: string;
    hidden?: boolean;
}

export interface FilterSpec {
    type: 'select' | 'boolean' | 'date_range' | 'belongs_to' | 'number_range' | 'text' | 'tags';
    name: string;
    label: string;
    options?: Option[];
    resource?: string;
    display?: string;
    true_label?: string;
    false_label?: string;
    // currency: a number_range over a Money column, in amounts of it.
    currency?: string;
}

export interface FieldSpec {
    type: 'text' | 'textarea' | 'number' | 'email' | 'password' | 'select' | 'toggle' | 'date' | 'datetime' | 'belongs_to' | 'belongs_to_many' | 'key_value' | 'rich_text' | 'file' | 'hidden'
        | 'radio' | 'tags' | 'markdown' | 'color' | 'slug' | 'section' | 'tab' | 'step' | 'repeater' | 'money' | 'time' | 'checkbox_list' | 'media';
    // currency is a Money field's ISO 4217 code.
    currency?: string;
    // shared is a Tags field's tag pool, when the panel keeps its tags.
    shared?: string;
    // translatable fields hold one value per content language.
    translatable?: boolean;
    name: string;
    // component is the app's registered field component, if any.
    component?: string;
    label: string;
    help?: string;
    placeholder?: string;
    options?: Option[];
    searchable?: boolean;
    resource?: string;
    display?: string;
    image?: boolean;
    disk?: string;
    max_kb?: number;
    // A password field that asks for the user's own, to be checked.
    current_password?: boolean;
    multiple?: boolean;
    max_files?: number;
    from?: string;
    width?: 'half';
    columns?: number;
    span?: number;
    fields?: FieldSpec[];
    min_items?: number;
    max_items?: number;
    add_label?: string;
    item_label?: string;
    default?: unknown;
    keys?: string[];
    key_label?: string;
    value_label?: string;
    read_only?: boolean;
    when?: { field: string; values: unknown[] };
    only?: 'create' | 'edit';
    rules: { required?: boolean; min?: number; max?: number; email?: boolean; regex?: string; unique?: string };
}

export interface Option {
    value: string | number | boolean;
    label: string;
}

export interface ResourceSchema {
    slug: string;
    label: string;
    singular?: string;
    icon?: string;
    default_sort?: string;
    soft_deletes?: boolean;
    // Kept out of the menu (InMenu); its pages open all the same.
    unlisted?: boolean;
    import?: boolean;
    group?: string;
    searchable: boolean;
    table: ColumnSpec[];
    form: FieldSpec[];
    filters: FilterSpec[];
    tabs?: { name: string; label: string }[];
    actions: ActionSpec[];
    can: { create: boolean; update: boolean; delete: boolean; restore: boolean; force_delete: boolean; export: boolean; import: boolean; trash: boolean };
    detail: ColumnSpec[];
    relations: RelationSpec[];
}

export interface RelationSpec {
    resource: string;
    foreign_key: string;
    label: string;
}

export interface ViewData {
    data: Row;
    labels?: Record<string, Record<string, string>>;
    columns: ColumnSpec[];
    // waiting are the columns whose form field is not shown for this record:
    // the one its VisibleWhen looks at holds another value.
    waiting?: string[];
}

export function fetchView(path: string, slug: string, id: string): Promise<ViewData> {
    return get<ViewData>(`${path}/api/view/${encodeURIComponent(slug)}/${encodeURIComponent(id)}`);
}

export interface ActionSpec {
    name: string;
    label: string;
    bulk: boolean;
    row: boolean;
    confirm?: string;
    destructive?: boolean;
    // Offered only in a SoftDeletes resource's trash.
    trash?: boolean;
    // The input the action asks for before it runs.
    form?: FieldSpec[];
    // header actions are buttons above the list, run on no record.
    header?: boolean;
    // One of the panel's icons, beside the label in a menu.
    icon?: string;
    // The user may not run it: no button, but the log still names it.
    denied?: boolean;
    // from_record opens the form, on one record, with that record's values.
    from_record?: boolean;
}

export interface FieldError {
    rule: string;
    value?: number;
}

export interface RecordData {
    data: Record<string, unknown>;
    labels: Record<string, string>;
    // version is the record's updated_at as the form saw it; sent back as
    // _version, it lets the server refuse a save over someone else's.
    version?: string;
    // BelongsToMany fields' current rows, with their labels.
    choices?: Record<string, { value: unknown; label: string }[]>;
    urls: Record<string, string>;
}

export interface Banner {
    text: string;
    button?: string;
    post?: string;
}

export interface Schema {
    banners?: Banner[];
    brand: string;
    path: string;
    resources: ResourceSchema[];
    activity?: boolean;
    profile?: boolean;
    settings?: boolean;
    notifications?: boolean;
    saved_views?: boolean;
    pages?: PageSpec[];
    // roles is whether this user may edit the role matrix.
    roles?: boolean;
    two_factor?: boolean;
    // tenants are the tenants this user may switch between; tenant is the current one.
    tenants?: Tenant[];
    tenant?: Tenant;
    // tenant_label is what the app calls a tenant; without it "Workspace".
    tenant_label?: string;
    // locales are the content languages of Translatable fields, the default first.
    locales?: string[];
    // dashboards is whether users may build their own dashboards.
    dashboards?: boolean;
    // themes are the looks on offer; theme and density the app's defaults.
    themes?: ThemeSpec[];
    theme?: string;
    density?: 'comfortable' | 'compact';
}

export interface ThemeSpec {
    name: string;
    label: string;
    description?: string;
    // pack is the collection a theme comes from, e.g. "Woodland".
    pack?: string;
}

export interface Tenant {
    id: string | number;
    name: string;
}

export const switchTenant = (path: string, id: Tenant['id']) => request<{ redirect: string }>('POST', `${path}/api/tenant`, { id });

export interface RoleMatrix {
    roles: { name: string; label: string; grants: Record<string, string[]> }[];
    resources: { slug: string; label: string; group?: string }[];
    ops: string[];
    super: string;
}

export const fetchRoles = (path: string) => get<RoleMatrix>(`${path}/api/roles`);
// saveRoles writes the roles in grants; seen is what the page showed of them,
// so that a right someone took away meanwhile does not come back (409).
type RoleGrants = Record<string, Record<string, string[]>>;
export const saveRoles = (path: string, grants: RoleGrants, seen: RoleGrants) => request<{ saved: boolean }>('PUT', `${path}/api/roles`, { ...grants, _seen: seen });

// PageSpec is an app's own page in the menu, at {path}/p/{slug}.
export interface PageSpec {
    slug: string;
    label: string;
    icon?: string;
    group?: string;
    description?: string;
}

// BlockData is one block of a page with its data.
export interface BlockData {
    type: 'widgets' | 'markdown' | 'table' | 'form';
    name?: string;
    label?: string;
    description?: string;
    half?: boolean;
    submit?: string;
    confirm?: string;
    empty?: string;
    failed?: boolean;
    widgets?: WidgetData[];
    text?: string;
    columns?: ColumnSpec[];
    rows?: Record<string, unknown>[];
    form?: FieldSpec[];
    values?: Record<string, unknown>;
}

export const fetchPage = (path: string, slug: string) =>
    get<{ page: PageSpec; blocks: BlockData[] }>(`${path}/api/pages/${encodeURIComponent(slug)}`);
export const runPageForm = (path: string, slug: string, form: string, values: Record<string, unknown>) =>
    request<{ message: string; redirect?: string; reveal?: string; note?: string }>('POST', `${path}/api/pages/${encodeURIComponent(slug)}/forms/${encodeURIComponent(form)}`, values);

// pressBanner POSTs a banner's button; its answer may name where to go.
export const pressBanner = (url: string) => changeSession(() => request<{ redirect?: string }>('POST', url, {}));

export interface ActivityEntry {
    id: number;
    resource: string;
    record_id: string;
    title: string | null;
    action: string;
    user_name: string | null;
    yours: boolean;
    changes?: Record<string, unknown>;
    created_at: string;
}

export interface ActivityPage {
    data: ActivityEntry[];
    // The "before" of the entries after these; null at the end.
    next: number | null;
}

export function fetchActivity(path: string, params: { before?: number; resource?: string; record?: string }): Promise<ActivityPage> {
    const q = new URLSearchParams();
    if (params.before) q.set('before', String(params.before));
    if (params.resource) q.set('resource', params.resource);
    if (params.record) q.set('record', params.record);
    return get(`${path}/api/activity?${q}`);
}

export type Row = Record<string, unknown> & { id: number | string };

export interface ListPage {
    data: Row[];
    current_page: number;
    last_page: number;
    per_page: number;
    total: number;
    sort: string;
    labels?: Record<string, Record<string, string>>;
    // Sum and Avg of summarized columns over every page.
    summary?: Record<string, { sum?: number; avg?: number }>;
}

export interface ListParams {
    page: number;
    perPage?: number;
    trashed?: boolean;
    // tab is a resource Tab's name; "" is All.
    tab?: string;
    sort: string;
    search: string;
    // Filter values keyed "name" or "name.from" / "name.to".
    filters: Record<string, string>;
    // parent narrows the list to one parent record's related rows.
    parent?: ParentRef;
}

export class ApiError extends Error {
    constructor(
        public status: number,
        message: string,
        public errors: Record<string, FieldError[]> = {},
        // data is the whole error body, for errors that carry more, like a
        // 409's changed_by.
        public data: Record<string, unknown> = {},
    ) {
        super(message);
    }

    // onFields is a refusal the form shows at its fields. A 422 without any,
    // such as a unique index on a column that is not in the form, has only its
    // message to show.
    get onFields(): boolean {
        return this.status === 422 && Object.keys(this.errors).length > 0;
    }
}

// The shell page renders the session's CSRF token; every write sends it back.
const csrfToken = document.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? '';

// background marks a request the panel sends by itself, such as the bell's
// poll: it does not keep an idle user signed in (Config.IdleTimeout).
export async function request<T>(method: string, url: string, body?: unknown, background = false): Promise<T> {
    if (method === 'GET') return read((signal) => send<T>(method, url, body, background, signal));
    const answer = await send<T>(method, url, body, background);
    // Where an answer sends the browser, it may be as somebody else.
    if ((answer as { redirect?: string } | undefined)?.redirect) askAgain();
    return answer;
}

async function send<T>(method: string, url: string, body: unknown, background: boolean, signal?: AbortSignal): Promise<T> {
    // A FormData body (a file) sets its own content type.
    const form = body instanceof FormData;
    const headers: Record<string, string> = { Accept: 'application/json' };
    if (background) headers['X-Admin-Background'] = '1';
    if (method !== 'GET') headers['X-CSRF-TOKEN'] = csrfToken;
    if (body !== undefined && !form) headers['Content-Type'] = 'application/json';

    const res = await fetch(url, {
        method,
        headers,
        credentials: 'same-origin',
        signal,
        body: body === undefined ? undefined : form ? body : JSON.stringify(body),
    });

    if (!res.ok) {
        let written: string | undefined;
        let errors = {};
        let data: Record<string, unknown> = {};
        try {
            data = await res.json();
            written = data.message as string | undefined;
            errors = data.errors ?? {};
        } catch {
            // not JSON.
        }
        let message = wording(res.status, written, t);
        if (res.status === 401) message = t.sessionExpired;
        // Laravel for Go answers a stale CSRF token with 403 and this header
        // (419 before v0.3): the session expired, not a missing right.
        if (res.headers.get('X-CSRF-Error') === 'token-mismatch') message = t.sessionExpired;
        throw new ApiError(res.status, message, errors, data);
    }
    if (res.status === 204) return undefined as T;
    try {
        return (await res.json()) as T;
    } catch {
        // A success that is not the panel's, such as a proxy's own page:
        // taking it for one would save a file or an import that is not there.
        throw new ApiError(res.status, t.badAnswer);
    }
}

const get = <T,>(url: string) => request<T>('GET', url);

export function fetchSchema(path: string): Promise<Schema> {
    return get<Schema>(`${path}/api/schema`);
}

// filterParam maps "city" → filter[city] and "created_at.from" → filter[created_at][from].
export function filterParam(key: string): string {
    const [name, part] = key.split('.');
    return part ? `filter[${name}][${part}]` : `filter[${name}]`;
}

// filtersFrom reads filter values back out of a URL's query string.
export function filtersFrom(search: URLSearchParams): Record<string, string> {
    const out: Record<string, string> = {};
    for (const [key, value] of search) {
        const m = key.match(/^filter\[([^\]]+)\](?:\[(from|to|min|max|label)\])?$/);
        if (m && value !== '') out[m[2] ? `${m[1]}.${m[2]}` : m[1]] = value;
    }
    return out;
}

const recordURL =(path: string, slug: string, id?: string | number) =>
    `${path}/api/r/${encodeURIComponent(slug)}${id === undefined ? '' : `/${encodeURIComponent(String(id))}`}`;

export function fetchRecord(path: string, slug: string, id: string): Promise<RecordData> {
    return get<RecordData>(recordURL(path, slug, id));
}

// createRecord saves a new record. From a parent's page it names the parent,
// so the record is that parent's whether or not the form has a field for it.
export function createRecord(path: string, slug: string, values: Record<string, unknown>, parent?: ParentRef): Promise<{ id: number | string }> {
    const q = new URLSearchParams();
    if (parent) setParent(q, parent);
    return request('POST', recordURL(path, slug) + (parent ? `?${q}` : ''), values);
}

export function updateRecord(path: string, slug: string, id: string, values: Record<string, unknown>): Promise<{ id: number | string }> {
    return request('PATCH', recordURL(path, slug, id), values);
}

export function deleteRecord(path: string, slug: string, id: string): Promise<void> {
    return request('DELETE', recordURL(path, slug, id));
}

export interface DashboardData {
    resources: { slug: string; total: number; recent: Row[]; labels?: Record<string, Record<string, string>> }[];
}

export interface SearchHit {
    id: string | number;
    title: string;
    subtitle?: string;
    image?: string;
}

export interface SearchGroup {
    slug: string;
    total: number;
    hits: SearchHit[];
}

export function fetchSearch(path: string, q: string): Promise<{ groups: SearchGroup[] }> {
    return get(`${path}/api/search?q=${encodeURIComponent(q)}`);
}

export interface StatData {
    value: number;
    delta?: number;
    hint?: string;
    trend?: number[];
}

export interface ChartData {
    labels: string[];
    // values is one series; series, when given, are several, named.
    values: number[] | null;
    series?: { name: string; values: number[] }[];
}

export interface WidgetData {
    type: 'stat' | 'line' | 'bar' | 'custom';
    component?: string;
    label: string;
    description?: string;
    half?: boolean;
    down_is_good?: boolean;
    // past_30: its change is the last 30 days against the 30 before.
    past_30?: boolean;
    // currency: the values are minor units of it.
    currency?: string;
    failed?: boolean;
    data: StatData | ChartData | unknown;
}

export function fetchWidgets(path: string): Promise<{ widgets: WidgetData[] }> {
    return get(`${path}/api/widgets`);
}

export function fetchDashboard(path: string): Promise<DashboardData> {
    return get<DashboardData>(`${path}/api/dashboard`);
}

// fetchTotals is every resource's record count, for the menu: the
// dashboard's numbers without its rows.
export function fetchTotals(path: string): Promise<{ resources: { slug: string; total: number }[] }> {
    return get(`${path}/api/totals`);
}

// uploadFile stores a file for a field; signal gives the upload up.
export async function uploadFile(path: string, slug: string, field: string, file: File, signal?: AbortSignal): Promise<{ path: string; url: string }> {
    const body = new FormData();
    body.append('file', file);
    return send('POST', `${path}/api/upload?resource=${encodeURIComponent(slug)}&field=${encodeURIComponent(field)}`, body, false, signal);
}

export interface ImportResult {
    rows: number;
    imported: number;
    columns: string[];
    ignored: string[];
    errors: { line: number; field: string; rule: string; value?: number }[];
    more?: number;
}

// importFile sends a CSV to the import endpoint. ok is false when the file
// or a row broke a rule; fileError then says what was wrong with the file.
export async function importFile(path: string, slug: string, file: File, dryRun: boolean): Promise<{ ok: boolean; result: ImportResult; fileError?: string }> {
    const body = new FormData();
    body.append('file', file);
    try {
        return { ok: true, result: await request<ImportResult>('POST', `${path}/api/r/${encodeURIComponent(slug)}/import?${importQuery(dryRun)}`, body) };
    } catch (err) {
        if (!(err instanceof ApiError) || err.status !== 422) throw err;
        const result = err.data as unknown as ImportResult;
        // A list names rows; an object, what is wrong with the file.
        if (Array.isArray(err.data.errors)) return { ok: false, result };
        const e = err.errors.file?.[0];
        return { ok: false, result, fileError: e ? t.rule(e.rule, e.value) : err.message };
    }
}

// Times in the file are on the user's clock, as an export writes them.
function importQuery(dryRun: boolean): URLSearchParams {
    const q = new URLSearchParams();
    if (dryRun) q.set('dry_run', '1');
    setZone(q);
    return q;
}

export const importTemplateURL = (path: string, slug: string) => `${path}/api/r/${encodeURIComponent(slug)}/import/template`;

export interface PageForm {
    data: Record<string, unknown>;
    form: FieldSpec[];
}

export const fetchProfile = (path: string) => get<PageForm>(`${path}/api/profile`);
export const saveProfile = (path: string, values: Record<string, unknown>) => request<{ saved: boolean }>('PATCH', `${path}/api/profile`, values);
export const fetchSettings = (path: string) => get<PageForm>(`${path}/api/settings`);
export const saveSettings = (path: string, values: Record<string, unknown>) => request<{ saved: boolean }>('PATCH', `${path}/api/settings`, values);

export interface NotificationItem {
    id: number;
    title: string;
    body: string | null;
    url: string | null;
    level: 'info' | 'success' | 'warning' | 'danger';
    read_at: string | null;
    created_at: string;
}

export const fetchNotifications = (path: string) => request<{ data: NotificationItem[]; unread: number }>('GET', `${path}/api/notifications`, undefined, true);
export const readNotifications = (path: string, body: { ids?: number[]; all?: boolean }) => request<{ read: number }>('POST', `${path}/api/notifications/read`, body);

export interface SavedView {
    id: number;
    name: string;
    query: string;
}

export const fetchViews = (path: string, slug: string) => get<{ data: SavedView[] }>(`${path}/api/views?resource=${encodeURIComponent(slug)}`);
export const saveView = (path: string, body: { resource: string; name: string; query: string }) => request<SavedView>('POST', `${path}/api/views`, body);
export const deleteView = (path: string, id: number) => request<void>('DELETE', `${path}/api/views/${id}`);

export interface UserInfo {
    name: string;
    email?: string;
    avatar?: string;
}

// alive tells the server the user is at work (Config.IdleTimeout).
export const alive = (path: string) => get<{ ok: boolean }>(`${path}/api/alive`);

export function fetchMe(path: string): Promise<UserInfo> {
    return get<UserInfo>(`${path}/api/me`);
}

export function login(path: string, body: { email: string; password: string; remember: boolean; next: string }): Promise<{ redirect?: string; two_factor?: boolean }> {
    return request('POST', `${path}/api/login`, body);
}

export const forgotPassword = (path: string, email: string) => request<{ sent: boolean }>('POST', `${path}/api/password/forgot`, { email });
export const checkReset = (path: string, email: string, token: string) =>
    get<{ valid: boolean }>(`${path}/api/password/check?email=${encodeURIComponent(email)}&token=${encodeURIComponent(token)}`);
export const resetPassword = (path: string, body: { email: string; token: string; password: string; password_confirmation: string }) =>
    request<{ redirect: string }>('POST', `${path}/api/password/reset`, body);

export const loginTwoFactor = (path: string, body: { code?: string; recovery_code?: string; next: string }) =>
    request<{ redirect: string }>('POST', `${path}/api/login/two-factor`, body);
export const fetchTwoFactor = (path: string) => get<{ enabled: boolean; recovery_left: number }>(`${path}/api/two-factor`);
export const enableTwoFactor = (path: string, password: string) => request<{ secret: string; uri: string }>('POST', `${path}/api/two-factor/enable`, { password });
export const confirmTwoFactor = (path: string, code: string) => request<{ recovery_codes: string[] }>('POST', `${path}/api/two-factor/confirm`, { code });
export const disableTwoFactor = (path: string, password: string) => request<{ enabled: boolean }>('POST', `${path}/api/two-factor/disable`, { password });
export const newRecoveryCodes = (path: string, password: string) => request<{ recovery_codes: string[] }>('POST', `${path}/api/two-factor/recovery-codes`, { password });

export function logout(path: string): Promise<{ redirect: string }> {
    return request('POST', `${path}/api/logout`);
}

export function runAction(path: string, slug: string, action: string, ids: Row['id'][], values?: Record<string, unknown>): Promise<{ message: string; count: number; redirect?: string; reveal?: string; note?: string }> {
    return request('POST', `${recordURL(path, slug)}/actions/${encodeURIComponent(action)}`, values ? { ids, values } : { ids });
}

// fetchActionValues is the record's values for an action's form.
export function fetchActionValues(path: string, slug: string, action: string, id: Row['id']): Promise<{ values: Record<string, unknown> }> {
    return get(`${recordURL(path, slug)}/actions/${encodeURIComponent(action)}/values/${encodeURIComponent(String(id))}`);
}

// fetchOptions is a picker's records: a resource's field's, or from the
// address from gives, such as a page form's.
export function fetchOptions(path: string, slug: string, field: string, params: { q?: string; ids?: string[] }, from?: string): Promise<{ data: Option[] }> {
    const q = new URLSearchParams();
    if (params.q) q.set('q', params.q);
    if (params.ids?.length) q.set('ids', params.ids.join(','));
    return get(`${from ?? recordURL(path, slug)}/options/${encodeURIComponent(field)}?${q}`);
}

// pageFormURL is where a page form's pickers ask for their records.
export const pageFormURL = (path: string, page: string, form: string) => `${path}/api/pages/${encodeURIComponent(page)}/forms/${encodeURIComponent(form)}`;

// ownFormURL is where the pickers of the panel's own forms do.
export const ownFormURL = (path: string, form: 'settings' | 'profile') => `${path}/api/${form}`;

export interface Counts {
    all: number;
    tabs: Record<string, number>;
    trash?: number;
}

// fetchCounts returns the row count of each list tab, for its badge.
export function fetchCounts(path: string, slug: string): Promise<Counts> {
    return get<Counts>(`${path}/api/r/${encodeURIComponent(slug)}/counts`);
}

// The list page arrives with its first answer (data-boot), for the page's
// own address; takePrimedList hands it to the list once, if the list's own
// request would be the same, so the table draws with rows at once.
let primed: { slug: string; params: Record<string, string>; data: ListPage } | undefined;
export function primeList(boot: typeof primed) {
    primed = boot;
}
const canonical = (q: URLSearchParams) => [...q.entries()].map(([k, v]) => `${k}=${v}`).sort().join('&');
export function takePrimedList(slug: string, params: ListParams): ListPage | undefined {
    const boot = primed;
    if (!boot || boot.slug !== slug || canonical(new URLSearchParams(boot.params)) !== canonical(listQuery(params))) return undefined;
    primed = undefined;
    return boot.data;
}

export function fetchList(path: string, slug: string, params: ListParams): Promise<ListPage> {
    return get<ListPage>(`${path}/api/r/${encodeURIComponent(slug)}?${listQuery(params)}`);
}

// exportURL downloads what the list shows, every page of it, as CSV.
export function exportURL(path: string, slug: string, params: ListParams, columns: string[]): string {
    const q = listQuery(params);
    q.delete('page');
    q.delete('per_page');
    q.set('columns', columns.join(','));
    // Times in the file are in the zone the list shows them in.
    setZone(q);
    return `${path}/api/r/${encodeURIComponent(slug)}/export?${q}`;
}

function setZone(q: URLSearchParams) {
    const zone = Intl.DateTimeFormat().resolvedOptions().timeZone;
    if (zone) q.set('tz', zone);
}

function listQuery(params: ListParams): URLSearchParams {
    const q = new URLSearchParams({ page: String(params.page) });
    if (params.perPage) q.set('per_page', String(params.perPage));
    if (params.trashed) q.set('trashed', '1');
    else if (params.tab) q.set('tab', params.tab);
    if (params.sort) q.set('sort', params.sort);
    if (params.search) q.set('search', params.search);
    for (const [key, value] of Object.entries(params.filters)) {
        if (!key.endsWith('.label')) q.set(filterParam(key), value);
        // A date filter's days are days here, as the list shows its times.
        if (value && (key.endsWith('.from') || key.endsWith('.to'))) setZone(q);
    }
    if (params.parent) {
        setParent(q, params.parent);
    }
    return q;
}

// fetchTagSuggestions lists a Shared Tags field's (or filter's) tags in use,
// most used first.
export function fetchTagSuggestions(path: string, slug: string, field: string, q: string): Promise<{ data: { name: string; uses: number }[] }> {
    return request('GET', `${path}/api/tags/${encodeURIComponent(slug)}/${encodeURIComponent(field)}?q=${encodeURIComponent(q)}`);
}

// User dashboards (Config.Dashboards).

export interface DashboardWidget {
    id: string;
    title?: string;
    type: 'stat' | 'line' | 'bar' | 'table';
    resource: string;
    metric: 'count' | 'sum' | 'avg' | 'min' | 'max';
    column?: string;
    date?: string;
    days?: number;
    interval?: 'day' | 'week' | 'month' | '';
    group?: string;
    tab?: string;
    size?: 'half' | 'full';
}

export interface DashboardSource {
    slug: string;
    label: string;
    numbers: { name: string; label: string; currency?: string }[];
    dates: { name: string; label: string }[];
    groups: { name: string; label: string }[];
    tabs: { name: string; label: string }[];
}

export interface DashboardSummary {
    id: number;
    name: string;
    shared: boolean;
    mine: boolean;
}

export interface Dashboard extends DashboardSummary {
    widgets: DashboardWidget[];
}

export interface DashboardWidgetData {
    id: string;
    data?: unknown;
    currency?: string;
    // failed has no data; denied says that it is not the viewer's to see.
    failed?: boolean;
    denied?: boolean;
}

export const fetchDashboards = (path: string) => get<{ data: DashboardSummary[]; sources: DashboardSource[] }>(`${path}/api/dashboards`);
export const fetchUserDashboard = (path: string, id: string) => get<Dashboard>(`${path}/api/dashboards/${encodeURIComponent(id)}`);
export const fetchDashboardData = (path: string, id: string) => get<{ data: DashboardWidgetData[] }>(`${path}/api/dashboards/${encodeURIComponent(id)}/data`);
export const createDashboard = (path: string, name: string) => request<{ id: number }>('POST', `${path}/api/dashboards`, { name, widgets: [] });
export const updateDashboard = (path: string, id: string, patch: Partial<Pick<Dashboard, 'name' | 'shared' | 'widgets'>>) =>
    request<{ id: number }>('PATCH', `${path}/api/dashboards/${encodeURIComponent(id)}`, patch);
export const deleteDashboard = (path: string, id: string) => request<void>('DELETE', `${path}/api/dashboards/${encodeURIComponent(id)}`);
