// The address is observed by the server; everything after the first delimiter is client supplied.
export function Requester({ value }: { value: string }) {
    const delimiter = value.indexOf(' | ');
    const address = delimiter < 0 ? value : value.slice(0, delimiter);
    const userAgent = delimiter < 0 ? '' : value.slice(delimiter + 3);
    return <><dt>Observed address</dt><dd>{address}</dd>
        <dt>User-Agent (client supplied)</dt><dd>{userAgent || '(not supplied)'}</dd></>;
}
