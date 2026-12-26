import { useEffect, useState } from 'preact/hooks';
import { api, NotFoundError } from '../api/client.js';
import type { components } from '../api/types.js';
import { showConfirm } from '../util/confirm.js';
import { Requester } from './Requester.js';
import { DeviceApproval } from './DeviceApproval.js';

type ApiToken = components['schemas']['APIToken'];

export function ApiTokens() {
    const [pending, setPending] = useState<components['schemas']['DeviceRequest'][]>([]);
    const [pendingError, setPendingError] = useState('');
    const [tokens, setTokens] = useState<ApiToken[]>([]);
    const [calendars, setCalendars] = useState<{ id: number; name: string }[]>([]);
    const [tokenError, setTokenError] = useState('');
    const [calendarError, setCalendarError] = useState('');
    const [loading, setLoading] = useState(true);
    const [calendarsLoading, setCalendarsLoading] = useState(true);
    const [busy, setBusy] = useState(false);

    async function reload() {
        setTokenError(''); setLoading(true);
        try { setTokens((await api.tokens.list()).items); }
        catch (e) { setTokenError(e instanceof Error ? e.message : 'Could not load API tokens'); }
        finally { setLoading(false); }
    }
    useEffect(() => {
        void reload();
        void reloadPending();
        void api.calendars.list().then(setCalendars).catch(() => setCalendarError('Could not load calendars.')).finally(() => setCalendarsLoading(false));
    }, []);

    async function reloadPending() {
        setPendingError('');
        try { setPending(await api.device.pending()); }
        catch (e) { setPendingError(e instanceof Error ? e.message : 'Could not load pending requests'); }
    }

    async function clearPending() {
        if (busy) return;
        setBusy(true);
        try {
            if (!await showConfirm('Clear pending and denied device requests? Waiting clients must start again. Approved requests and existing tokens remain valid. Issuance limits still apply.', {
                title: 'Clear pending device requests', okText: 'Clear', cancelText: 'Keep', danger: true,
            })) return;
            await api.device.clearPending();
            await reloadPending();
        } catch (e) { setPendingError(e instanceof Error ? e.message : 'Could not clear requests'); }
        finally { setBusy(false); }
    }

    async function revoke(token: ApiToken) {
        if (busy) return;
        setBusy(true);
        try {
            if (!await showConfirm(`Revoke "${token.name}"? Any client using it will immediately lose access.`, {
                title: 'Revoke API token', okText: 'Revoke', cancelText: 'Keep', danger: true,
            })) return;
            setTokenError('');
            await api.tokens.revoke(token.slug);
            setTokens(current => current.filter(item => item.slug !== token.slug));
            await reload();
        } catch (e) {
            if (e instanceof NotFoundError) {
                setTokens(current => current.filter(item => item.slug !== token.slug));
                await reload();
            } else setTokenError(e instanceof Error ? e.message : 'Could not revoke token');
        }
        finally { setBusy(false); }
    }

    return <section class="api-tokens-settings">
        <h3>API Tokens</h3>
        <p>Tokens can read their granted calendars until they expire. Use mycal-token login or create to obtain a token; existing token secrets cannot be shown again.</p>
        {calendarError && <p role="alert">{calendarError}</p>}
        <DeviceApproval resources={calendars} scopePrefix="calendar" resourcesLoading={calendarsLoading} onDecision={() => { void reload(); void reloadPending(); }} />
        <h3>Pending device requests</h3>
        <p>Approve only through the code from your CLI. Observed addresses may identify a proxy; loopback does not establish a local login.</p>
        <p>Clearing removes pending and denied requests so their clients must start again. Approved exchanges and existing tokens remain valid. Issuance limits still apply.</p>
        {pendingError && <p role="alert">{pendingError}</p>}
        <button type="button" class="small-btn" disabled={busy} onClick={() => void reloadPending()}>Refresh pending requests</button>
        <button type="button" class="small-btn danger" disabled={busy} onClick={() => void clearPending()}>Clear pending requests</button>
        {!pendingError && pending.length === 0 && <p>No pending device requests.</p>}
        <ul class="pending-device-list">{pending.map((item, index) => <li key={index}>
            <dl><dt>Client</dt><dd>{item.client_id}</dd><dt>Token name</dt><dd>{item.name}</dd>
                <Requester value={item.requester} />
                <dt>Requested scope</dt><dd>{item.scope.length ? item.scope.map(scope => calendars.find(c => `calendar:${c.id}` === scope)?.name ?? scope).join(', ') : 'No suggestion'}</dd>
                <dt>Requested lifetime</dt><dd>{item.lifetime}</dd>
                <dt>Requested</dt><dd>{Math.max(0, Math.floor((Date.now() - new Date(item.created_at).getTime()) / 60000))} minutes ago ({new Date(item.created_at).toLocaleString()})</dd>
                <dt>Expires</dt><dd>{new Date(item.expires_at).toLocaleString()}</dd>
            </dl>
        </li>)}</ul>
        <h3>Existing tokens</h3>
        {tokenError && <p role="alert">{tokenError}</p>}
        {loading ? <p role="status">Loading API tokens…</p> : !tokenError && tokens.length === 0 && <p>No API tokens.</p>}
        <ul class="api-token-list">{tokens.map(token => <li key={token.slug}>
            <strong>{token.name}</strong> (<code>{token.slug}</code>) {new Date(token.expires_at).getTime() <= Date.now() ? '(expired)' : ''}
            <p>Expires {new Date(token.expires_at).toLocaleString()} — {token.calendar_ids.map(id => calendars.find(calendar => calendar.id === id)?.name ?? `Calendar ${id}`).join(', ')}</p>
            <button type="button" class="small-btn danger" disabled={busy} onClick={() => void revoke(token)}>Revoke</button>
        </li>)}</ul>
    </section>;
}
