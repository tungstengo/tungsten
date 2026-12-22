// The sign-in page's "Forgot password?" pages: ask for a link by email, and
// set a new password from that link. Both are open to guests.

import { useMutation, useQuery } from '@tanstack/react-query';
import { CircleCheck, LoaderCircle, MailCheck, TriangleAlert } from 'lucide-react';
import { useState } from 'react';

import { ApiError, checkReset, forgotPassword, resetPassword } from './api';
import { BrandMark } from './Brand';
import { t } from './i18n';
import { PageTitle } from './PageTitle';

export function AuthCard({ brand, title, intro, children }: { brand: string; title: string; intro?: string; children: React.ReactNode }) {
    return (
        <main className="grid min-h-full place-items-center px-4 py-12">
            <div className="w-full max-w-sm animate-rise">
                <div className="mb-6 flex items-center justify-center gap-2.5">
                    <BrandMark brand={brand} size="size-8" />
                    <span className="text-[15px] font-semibold tracking-tight">{brand}</span>
                </div>
                <div className="adm-card rounded-xl border border-line bg-surface p-8 shadow-card max-sm:p-6">
                    <PageTitle>{title}</PageTitle>
                    {intro && <p className="mt-1.5 text-sm text-ink-muted">{intro}</p>}
                    <div className="mt-6">{children}</div>
                </div>
            </div>
        </main>
    );
}

export const authInput = (bad: boolean) =>
    `h-10 w-full rounded-md border bg-surface px-3 text-sm focus:ring-2 focus:outline-none ${
        bad ? 'border-danger focus:ring-danger/60' : 'border-line-strong focus:border-accent focus:ring-accent/70'
    }`;

const primary =
    'inline-flex h-10 w-full items-center justify-center gap-2 rounded-md bg-ink text-sm font-medium text-canvas shadow-lift transition-opacity hover:opacity-90 disabled:opacity-60';

function errorOf(error: unknown, name: string): string | undefined {
    const first = error instanceof ApiError ? error.errors[name]?.[0] : undefined;
    return first ? t.rule(first.rule, first.value) : undefined;
}

function Field({ id, label, error, ...input }: { id: string; label: string; error?: string } & React.InputHTMLAttributes<HTMLInputElement>) {
    return (
        <div className="flex flex-col gap-1.5">
            <label htmlFor={id} className="text-sm font-medium">{label}</label>
            <input
                id={id}
                aria-invalid={!!error || undefined}
                aria-describedby={error ? `${id}-error` : undefined}
                className={authInput(!!error)}
                {...input}
            />
            {error && <p id={`${id}-error`} className="text-sm text-danger">{error}</p>}
        </div>
    );
}

function Failure({ error }: { error: unknown }) {
    if (!error || (error instanceof ApiError && error.status === 422)) return null;
    return (
        <p role="alert" className="flex items-start gap-2 rounded-md bg-danger-soft px-3 py-2.5 text-sm text-danger">
            <TriangleAlert className="mt-0.5 size-4 shrink-0" />
            {(error as Error).message}
        </p>
    );
}

export function ForgotPasswordPage({ path, brand }: { path: string; brand: string }) {
    const [email, setEmail] = useState('');
    const send = useMutation({ mutationFn: () => forgotPassword(path, email) });

    if (send.isSuccess) {
        return (
            <AuthCard brand={brand} title={t.checkInbox}>
                <p className="flex items-start gap-3 rounded-md bg-positive-soft px-3 py-3 text-sm">
                    <MailCheck className="mt-0.5 size-4 shrink-0 text-positive" />
                    {t.linkSent(email)}
                </p>
                <a href={`${path}/login`} className="mt-6 block text-center text-sm font-medium text-accent hover:underline">{t.backToSignIn}</a>
            </AuthCard>
        );
    }
    return (
        <AuthCard brand={brand} title={t.forgotTitle} intro={t.forgotIntro}>
            <form
                noValidate
                onSubmit={(e) => {
                    e.preventDefault();
                    send.mutate();
                }}
                className="flex flex-col gap-4"
            >
                <Failure error={send.error} />
                <Field id="forgot-email" label={t.email} type="email" autoComplete="username" autoFocus value={email} onChange={(e) => setEmail(e.target.value)} error={errorOf(send.error, 'email')} />
                <button type="submit" disabled={send.isPending} className={`mt-2 ${primary}`}>
                    {send.isPending && <LoaderCircle className="size-4 animate-spin" />}
                    {t.sendLink}
                </button>
                <a href={`${path}/login`} className="text-center text-sm text-ink-muted hover:text-ink hover:underline">{t.backToSignIn}</a>
            </form>
        </AuthCard>
    );
}

export function ResetPasswordPage({ path, brand, token }: { path: string; brand: string; token: string }) {
    const email = new URLSearchParams(window.location.search).get('email') ?? '';
    const [password, setPassword] = useState('');
    const [confirm, setConfirm] = useState('');
    // An expired or used link says so before the user types a password.
    const check = useQuery({ queryKey: ['reset', token], queryFn: () => checkReset(path, email, token), retry: false });
    const save = useMutation({
        mutationFn: () => resetPassword(path, { email, token, password, password_confirmation: confirm }),
        onSuccess: (res) => window.location.assign(res.redirect),
    });

    if (check.isPending) return <AuthCard brand={brand} title={t.newPasswordTitle}><LoaderCircle className="mx-auto size-5 animate-spin text-ink-faint" /></AuthCard>;
    const expired = (check.isSuccess && !check.data.valid) || errorOf(save.error, 'email');
    if (expired) {
        return (
            <AuthCard brand={brand} title={t.linkExpiredTitle}>
                <p className="flex items-start gap-2 rounded-md bg-warning-soft px-3 py-2.5 text-sm">
                    <TriangleAlert className="mt-0.5 size-4 shrink-0 text-warning" />
                    {t.linkExpired}
                </p>
                <a href={`${path}/forgot-password`} className={`mt-6 ${primary}`}>{t.sendLink}</a>
            </AuthCard>
        );
    }
    return (
        <AuthCard brand={brand} title={t.newPasswordTitle} intro={t.newPasswordIntro}>
            <form
                noValidate
                onSubmit={(e) => {
                    e.preventDefault();
                    save.mutate();
                }}
                className="flex flex-col gap-4"
            >
                <Failure error={save.error ?? check.error} />
                {/* The email is there for the password manager, which saves the new password under it. */}
                <Field id="reset-email" label={t.email} type="email" autoComplete="username" value={email} readOnly className={`${authInput(false)} bg-surface-sunken text-ink-muted`} />
                <Field id="reset-password" label={t.newPassword} type="password" autoComplete="new-password" autoFocus value={password} onChange={(e) => setPassword(e.target.value)} error={errorOf(save.error, 'password')} />
                <Field id="reset-confirm" label={t.repeatPassword} type="password" autoComplete="new-password" value={confirm} onChange={(e) => setConfirm(e.target.value)} error={errorOf(save.error, 'password_confirmation')} />
                <button type="submit" disabled={save.isPending} className={`mt-2 ${primary}`}>
                    {save.isPending && <LoaderCircle className="size-4 animate-spin" />}
                    {t.savePassword}
                </button>
            </form>
        </AuthCard>
    );
}

// ResetDone is the sign-in page's note after a reset.
export function ResetDone() {
    return (
        <p role="status" className="flex items-start gap-2 rounded-md bg-positive-soft px-3 py-2.5 text-sm">
            <CircleCheck className="mt-0.5 size-4 shrink-0 text-positive" />
            {t.resetDone}
        </p>
    );
}
