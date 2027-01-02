// The panel's own pages with a form: the user's profile and the app's
// settings. Both load a form spec and its values, and save with PATCH.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { KeyRound, LoaderCircle } from 'lucide-react';
import { useEffect } from 'react';
import { Controller, useForm, useWatch, type Control } from 'react-hook-form';

import { Centered, ErrorState } from './App';
import { ApiError, fetchProfile, fetchSettings, ownFormURL, saveProfile, saveSettings, type PageForm } from './api';
import { changedFields } from './changed';
import { t } from './i18n';
import { ErrorBanner } from './ErrorBanner';
import { useHeld } from './held';
import { PageTitle } from './PageTitle';
import { useUnsavedGuard } from './router';
import { conditionsOf } from './conditions';
import { cellClass, ContentLanguage, FormFailed, FormField, gridClass, initialValues, sectionsOf, submitting, type Values } from './RecordForm';

// The server's default profile fields are labelled in English; show them in
// the user's language. Fields an app labels itself are left as they are.
const defaultLabels: Record<string, () => string> = { Name: () => t.yourName, Email: () => t.yourEmail, Password: () => t.newPassword };

export function ProfilePage({ path, notify }: { path: string; notify: (msg: string) => void }) {
    return (
        <FormPage
            path={path}
            notify={notify}
            queryKey="profile"
            title={t.profile}
            intro={t.profileIntro}
            load={async () => {
                const page = await fetchProfile(path);
                return { ...page, form: page.form.map((f) => (defaultLabels[f.label] ? { ...f, label: defaultLabels[f.label]() } : f)) };
            }}
            save={(v) => saveProfile(path, v)}
            withCurrentPassword
        />
    );
}

export function SettingsPage({ path, notify }: { path: string; notify: (msg: string) => void }) {
    return (
        <FormPage
            path={path}
            notify={notify}
            queryKey="settings"
            title={t.settings}
            intro={t.settingsIntro}
            load={() => fetchSettings(path)}
            save={(v) => saveSettings(path, v)}
        />
    );
}

type OwnForm = 'settings' | 'profile';

function FormPage({ path, notify, queryKey, title, intro, load, save, withCurrentPassword }: {
    path: string;
    notify: (msg: string) => void;
    queryKey: OwnForm;
    title: string;
    intro: string;
    load: () => Promise<PageForm>;
    save: (values: Values) => Promise<unknown>;
    withCurrentPassword?: boolean;
}) {
    const page = useQuery({ queryKey: [queryKey], queryFn: load });
    const { data, typed, setTyped } = useHeld(page.data);
    if (page.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (page.isError && !typed) return <ErrorState error={page.error} onRetry={() => page.refetch()} />;
    return (
        <PageEditor
            key={JSON.stringify(data!.data)}
            path={path}
            notify={notify}
            queryKey={queryKey}
            title={title}
            intro={intro}
            page={data!}
            onTyped={setTyped}
            save={save}
            withCurrentPassword={withCurrentPassword}
        />
    );
}

function PageEditor({ path, notify, queryKey, title, intro, page, onTyped, save, withCurrentPassword }: {
    path: string;
    notify: (msg: string) => void;
    queryKey: OwnForm;
    title: string;
    intro: string;
    page: PageForm;
    onTyped: (typed: boolean) => void;
    save: (values: Values) => Promise<unknown>;
    withCurrentPassword?: boolean;
}) {
    const queries = useQueryClient();
    const held = useForm<Values>({
        defaultValues: { ...initialValues(page.form, page.data), current_password: '' },
    });
    const { control, setError, reset, getValues, formState } = held;
    const typed = formState.isDirty;
    useUnsavedGuard(typed);
    useEffect(() => onTyped(typed), [typed, onTyped]);
    const password = page.form.find((f) => f.type === 'password');
    const secrets = ['current_password', ...page.form.filter((f) => f.type === 'password').map((f) => f.name)];
    const email = page.form.find((f) => f.type === 'email');

    const mutation = useMutation({
        mutationFn: (values: Values) => save({ ...values, _changed: changedFields(formState.defaultValues, values) }),
        onSuccess: async (_saved, values) => {
            await queries.invalidateQueries({ queryKey: [queryKey] });
            await queries.invalidateQueries({ queryKey: ['me'] });
            await queries.invalidateQueries({ queryKey: ['schema'] });
            // What was sent is stored, so the form takes the stored values, but
            // for what was typed since: that is still to be saved. A password
            // has done its work and leaves its box.
            const now = getValues();
            const since = changedFields(values, now);
            reset({ ...values, ...Object.fromEntries(secrets.map((name) => [name, ''])) });
            // By a reset too: setValue would leave a Repeater's rows as they
            // were sent, and one added since out of sight in the form.
            if (since.length > 0) reset({ ...getValues(), ...Object.fromEntries(since.map((name) => [name, now[name]])) }, { keepDefaultValues: true });
            notify(t.saved);
        },
        onError: (error) => {
            if (error instanceof ApiError && error.status === 422) {
                for (const [name, errs] of Object.entries(error.errors)) {
                    setError(name, { type: errs[0].rule, message: t.rule(errs[0].rule, errs[0].value) });
                }
            }
        },
    });
    const failed = mutation.error && !(mutation.error instanceof ApiError && mutation.error.onFields) ? mutation.error : undefined;

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-2xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <PageTitle>{title}</PageTitle>
                <p className="mt-0.5 mb-6 text-sm text-ink-muted">{intro}</p>
                <form noValidate onSubmit={submitting(held, (v) => mutation.mutate(v))} className="adm-card rounded-xl border border-line bg-surface shadow-card">
                    <ErrorBanner errors={Object.keys(formState.errors).length} submits={formState.submitCount} />
                    {failed && <FormFailed message={failed.message} />}
                    {page.form.some((f) => f.translatable) && (
                        <div className="flex justify-end px-5 pt-4">
                            <ContentLanguage />
                        </div>
                    )}
                    {sectionsOf(page.form).map((section, i) => (
                        <section key={i} className={i > 0 ? 'border-t border-line' : ''}>
                            {section.title && (
                                <header className="px-5 pt-5">
                                    <h2 className="text-[15px] font-semibold tracking-tight">{section.title}</h2>
                                    {section.help && <p className="mt-0.5 text-sm text-ink-muted">{section.help}</p>}
                                </header>
                            )}
                            <div className={gridClass(section)}>
                                {section.fields.map((field) => (
                                    <FormField
                                        key={field.name}
                                        control={control}
                                        field={field}
                                        conditions={conditionsOf(field, page.form)}
                                        className={cellClass(field, section)}
                                        editing
                                        path={path}
                                        slug={queryKey}
                                        input={{ optionsFrom: ownFormURL(path, queryKey) }}
                                    />
                                ))}
                                {withCurrentPassword && password && i === sectionsOf(page.form).length - 1 && (
                                    <CurrentPassword control={control} passwordField={password.name} emailField={email?.name} email={email ? String(formState.defaultValues?.[email.name] ?? '') : ''} />
                                )}
                            </div>
                        </section>
                    ))}
                    <footer className="flex justify-end border-t border-line px-5 py-3">
                        <button
                            type="submit"
                            disabled={mutation.isPending}
                            className="inline-flex h-9 items-center gap-2 rounded-md bg-ink px-4 text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60"
                        >
                            {mutation.isPending && <LoaderCircle className="size-4 animate-spin" />}
                            {t.save}
                        </button>
                    </footer>
                </form>
            </div>
        </div>
    );
}

// CurrentPassword appears once a new password is typed or the email is
// changed: the server asks for the current password before either.
function CurrentPassword({ control, passwordField, emailField, email }: { control: Control<Values>; passwordField: string; emailField?: string; email: string }) {
    const typed = useWatch({ control, name: passwordField });
    const newEmail = useWatch({ control, name: emailField ?? passwordField });
    const emailChanged = !!emailField && String(newEmail ?? '').trim().toLowerCase() !== email.trim().toLowerCase();
    if (!typed && !emailChanged) return null;
    return (
        <div className="col-span-full min-w-0">
            <Controller
                name="current_password"
                control={control}
                render={({ field: input, fieldState }) => (
                    <div className="flex flex-col gap-1.5 rounded-md border border-line bg-surface-sunken/50 p-3">
                        <label htmlFor="field-current_password" className="flex items-center gap-2 text-sm font-medium">
                            <KeyRound className="size-4 text-ink-faint" />
                            {t.currentPassword}
                        </label>
                        <input
                            id="field-current_password"
                            type="password"
                            autoComplete="current-password"
                            value={String(input.value ?? '')}
                            onChange={(e) => input.onChange(e.target.value)}
                            aria-invalid={!!fieldState.error || undefined}
                            className={`h-9 w-full rounded-md border bg-surface px-3 text-sm focus:ring-2 focus:outline-none ${fieldState.error ? 'border-danger focus:ring-danger/60' : 'border-line-strong focus:border-accent focus:ring-accent/70'}`}
                        />
                        {fieldState.error ? <p className="text-sm text-danger">{fieldState.error.message}</p> : <p className="text-sm text-ink-muted">{t.currentPasswordHelp}</p>}
                    </div>
                )}
            />
        </div>
    );
}
