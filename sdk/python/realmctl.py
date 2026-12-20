"""Small server-side client for realmctl Open API v1. Python 3.9+, stdlib only."""

import base64
import hashlib
import hmac
import http.client
import json
import re
import secrets
import ssl
import time
from contextlib import contextmanager
from urllib.parse import parse_qs, urlencode, urlsplit

LOCAL = "http://127.0.0.1:8687"


class Problem(Exception):
    def __init__(self, status, detail, retry_after=None):
        self.retry_after = retry_after
        self.status = status
        self.detail = detail
        self.code = detail.get("code", detail.get("error", "invalid_response"))
        self.operation_id = detail.get("operation_id")
        self.request_id = detail.get("request_id")
        super().__init__(f"HTTP {status} {self.code} (request {self.request_id})")


def _id(value):
    if not re.fullmatch(r"[A-Za-z0-9_-]{1,64}", value):
        raise ValueError("Invalid resource ID")
    return value


def _page(limit, offset, since=None):
    if (
        type(limit) is not int
        or not 1 <= limit <= 100
        or type(offset) is not int
        or not 0 <= offset <= 10000000
    ):
        raise ValueError("Expected limit 1..100 and a nonnegative offset")
    fields = {"limit": limit, "offset": offset}
    if since is not None:
        fields["since"] = since
    return "?" + urlencode(fields)


def _origin(value):
    uri = urlsplit(value)
    if (
        not uri.hostname
        or uri.username is not None
        or uri.password is not None
        or uri.query
        or uri.fragment
        or uri.path not in ("", "/")
        or "\\" in value
        or not (
            uri.scheme == "https"
            or uri.scheme == "http"
            and uri.hostname in ("127.0.0.1", "::1")
        )
    ):
        raise ValueError("Expected HTTPS origin or literal loopback HTTP origin")
    return value.rstrip("/")


class _Transport:
    def __init__(self, origin, ca_file=None):
        self.origin = _origin(origin)
        self._uri = urlsplit(self.origin)
        self._tls = (
            ssl.create_default_context(cafile=ca_file)
            if self._uri.scheme == "https"
            else None
        )

    @contextmanager
    def send(self, method, path, headers, body=None):
        host, port = self._uri.hostname, self._uri.port
        conn = (
            http.client.HTTPSConnection(host, port, timeout=70, context=self._tls)
            if self._tls
            else http.client.HTTPConnection(host, port, timeout=70)
        )
        try:
            conn.request(method, path, body=body, headers=headers)
            res = conn.getresponse()
            if not 200 <= res.status < 300:
                try:
                    problem = json.loads(res.read(65536))
                except (ValueError, UnicodeError):
                    problem = {}
                retry = res.getheader("Retry-After") or ""
                raise Problem(
                    res.status,
                    problem if isinstance(problem, dict) else {},
                    int(retry) if retry.isdigit() and len(retry) < 9 else None,
                )
            yield res
        finally:
            conn.close()


class Client:
    """An application key or delegated access token, never a panel password."""

    def __init__(self, token, origin=LOCAL, *, ca_file=None):
        if not re.fullmatch(r"(rci|rca)_[A-Za-z0-9_-]{43}", token):
            raise ValueError("Expected a service key or an OAuth access token")
        self._transport = _Transport(origin, ca_file)
        self._auth = {"Authorization": "Bearer " + token}

    def _json(
        self,
        path,
        method="GET",
        payload=None,
        etag=None,
        key=None,
        preview=None,
        *,
        check=False,
        cancel=False,
    ):
        headers = dict(self._auth)
        body = None
        if payload is not None:
            headers["Content-Type"] = "application/json"
            body = json.dumps(payload, separators=(",", ":"), allow_nan=False).encode()
        if method != "GET" and not check:
            if not etag:
                raise ValueError("Read the resource first and keep its original ETag")
            headers["If-Match"] = etag
            if not path.endswith("/preview") and not cancel:
                if not key:
                    raise ValueError("Supply an idempotency key for this intent")
                headers["Idempotency-Key"] = key
        if preview:
            headers["X-Preview-ID"] = preview
        with self._transport.send(method, "/api/v1" + path, headers, body) as res:
            return json.load(res), res.getheader("ETag")

    def capabilities(self):
        return self._json("/capabilities")[0]

    def servers(self):
        return self._json("/servers")[0]["items"]

    def alerts(self):
        return self._json("/alerts")[0]["items"]

    def metrics(self, server):
        return self._json(f"/servers/{_id(server)}/metrics")[0]

    def operation(self, operation_id):
        return self._json(f"/operations/{_id(operation_id)}")[0]

    def rules(self, server):
        """Return ({items, can_create}, strong collection ETag)."""
        return self._json(f"/servers/{_id(server)}/rules")

    def rule(self, server, rule):
        """Return (rule, strong item ETag)."""
        return self._json(f"/servers/{_id(server)}/rules/{_id(rule)}")

    def create(self, server, definition, etag, key):
        return self._json(
            f"/servers/{_id(server)}/rules", "POST", definition, etag, key
        )[0]

    def update(self, server, rule, definition, etag, key):
        return self._json(
            f"/servers/{_id(server)}/rules/{_id(rule)}", "PUT", definition, etag, key
        )[0]

    def delete(self, server, rule, etag, key):
        return self._json(
            f"/servers/{_id(server)}/rules/{_id(rule)}", "DELETE", None, etag, key
        )[0]

    def toggle(self, server, rule, enabled, etag, key):
        if type(enabled) is not bool:
            raise TypeError("enabled must be a bool")
        return self._json(
            f"/servers/{_id(server)}/rules/{_id(rule)}",
            "PATCH",
            {"enabled": enabled},
            etag,
            key,
        )[0]

    def preview(self, server, changes, etag):
        return self._json(
            f"/servers/{_id(server)}/changes/preview",
            "POST",
            {"changes": changes},
            etag,
        )[0]

    def commit(self, server, changes, etag, key, preview_id):
        return self._json(
            f"/servers/{_id(server)}/changes",
            "POST",
            {"changes": changes},
            etag,
            key,
            preview_id,
        )[0]

    def server_page(self, *, limit=25, offset=0):
        return self._json("/servers" + _page(limit, offset))[0]

    def server(self, server):
        return self._json(f"/servers/{_id(server)}")[0]

    def permissions(self, server):
        return self._json(f"/servers/{_id(server)}/permissions")[0]

    def ports(self, server):
        return self._json(f"/servers/{_id(server)}/ports")[0]

    def check_ports(self, server, query):
        """Recommend or check ports without reserving them."""
        return self._json(f"/servers/{_id(server)}/ports", "POST", query, check=True)[0]

    def rule_page(self, server, *, limit=25, offset=0):
        return self._json(f"/servers/{_id(server)}/rules" + _page(limit, offset))

    def usage(self):
        return self._json("/usage")[0]

    def events(self, *, limit=25, offset=0, since=None):
        return self._json("/events" + _page(limit, offset, since))[0]

    def paths(self, *, limit=25, offset=0, since=None):
        return self._json("/paths" + _page(limit, offset, since))[0]

    def path(self, path_id):
        """Return (path, current read ETag). Commits use the plan's own ETag."""
        return self._json(f"/paths/{_id(path_id)}")

    def health(self, *, limit=25, offset=0, since=None):
        return self._json("/paths/health" + _page(limit, offset, since))[0]

    def path_health(self, path_id):
        return self._json(f"/paths/{_id(path_id)}/health")[0]

    def check_path(self, path_id):
        return self._json(f"/paths/{_id(path_id)}/check", "POST", check=True)[0]

    def check_paths(self, ids):
        return self._json("/paths/check", "POST", {"path_ids": list(ids)}, check=True)[
            0
        ]

    def test_points(self, *, limit=25, offset=0):
        return self._json("/test-points" + _page(limit, offset))[0]

    def proposals(self, *, limit=25, offset=0, since=None):
        return self._json("/proposals" + _page(limit, offset, since))[0]

    def proposal(self, proposal_id):
        return self._json(f"/proposals/{_id(proposal_id)}")

    def cancel_proposal(self, proposal_id, etag):
        return self._json(
            f"/proposals/{_id(proposal_id)}/cancel", "POST", etag=etag, cancel=True
        )[0]

    def preview_intent(self, intent):
        """Plan a rules or paths intent. Returns (plan, strong ETag)."""
        return self._json("/changes/preview", "POST", intent, check=True)

    def preview_paths(self, intent):
        return self._json("/paths/preview", "POST", intent, check=True)

    def preview_proposal(self, intent):
        return self._json("/proposals/preview", "POST", intent, check=True)

    def _submit(self, path, method, payload, preview, key):
        plan, etag = preview
        ident = plan.get("preview_id")
        if not ident or etag != f'"{ident}"':
            raise ValueError("Expected the original plan and its strong ETag")
        if path != "/proposals" and plan.get("can_execute") is not True:
            raise ValueError("This plan requires an explicit proposal")
        return self._json(path, method, payload, etag, key, ident)[0]

    def submit_intent(self, intent, preview, key):
        return self._submit("/changes", "POST", intent, preview, key)

    def submit_paths(self, intent, preview, key):
        return self._submit("/paths", "POST", intent, preview, key)

    def update_path(self, path_id, spec, preview, key):
        """Preview one update in a PathIntent, then send its path object."""
        return self._submit(f"/paths/{_id(path_id)}", "PUT", spec, preview, key)

    def delete_path(self, path_id, preview, key):
        return self._submit(f"/paths/{_id(path_id)}", "DELETE", None, preview, key)

    def submit_proposal(self, intent, preview, key):
        """Always request independent review. Never auto-fallback after a denial."""
        return self._submit("/proposals", "POST", intent, preview, key)

    def snapshots(self):
        """Yield all snapshots for one SSE connection. Reconnect with backoff on EOF."""
        with self._transport.send("GET", "/api/v1/stream", self._auth) as res:
            if res.getheader("Content-Type", "").split(";")[0] != "text/event-stream":
                raise ValueError("Unexpected content type")
            kind = None
            for raw in res:
                line = raw.decode().rstrip("\r\n")
                if line.startswith("event: "):
                    kind = line[7:]
                elif line.startswith("data: ") and kind == "snapshot":
                    yield json.loads(line[6:])


def _b64(raw):
    return base64.urlsafe_b64encode(raw).decode().rstrip("=")


class OAuth:
    """Confidential client for a trusted application backend."""

    def __init__(self, client_id, secret, redirect, origin=LOCAL, *, ca_file=None):
        self._transport = _Transport(origin, ca_file)
        self.client_id = _id(client_id)
        self.redirect = redirect
        self._auth = (
            "Basic " + base64.b64encode((client_id + ":" + secret).encode()).decode()
        )

    def authorize(self, scopes):
        """Keep state and verifier in a short-lived, single-use user session."""
        state, verifier = secrets.token_urlsafe(32), secrets.token_urlsafe(48)
        challenge = _b64(hashlib.sha256(verifier.encode()).digest())
        params = {
            "client_id": self.client_id,
            "response_type": "code",
            "redirect_uri": self.redirect,
            "state": state,
            "scope": " ".join(scopes),
            "code_challenge_method": "S256",
            "code_challenge": challenge,
            "resource": self._transport.origin + "/api/v1",
        }
        return (
            self._transport.origin + "/oauth/authorize?" + urlencode(params),
            state,
            verifier,
        )

    def _form(self, endpoint, **params):
        headers = {
            "Authorization": self._auth,
            "Content-Type": "application/x-www-form-urlencoded",
        }
        with self._transport.send(
            "POST", "/oauth/" + endpoint, headers, urlencode(params).encode()
        ) as res:
            return None if endpoint == "revoke" else json.load(res)

    def exchange(self, callback_url, state, verifier):
        callback = urlsplit(callback_url)
        params = parse_qs(callback.query, strict_parsing=True, keep_blank_values=True)
        if (
            callback_url.partition("?")[0] != self.redirect
            or callback.fragment
            or params.get("iss") != [self._transport.origin]
            or params.get("state") != [state]
            or not state
            or len(params.get("code", [])) != 1
        ):
            raise ValueError("Callback rejected or authorization denied")
        return self._form(
            "token",
            grant_type="authorization_code",
            code=params["code"][0],
            redirect_uri=self.redirect,
            code_verifier=verifier,
        )

    def refresh(self, token):
        return self._form("token", grant_type="refresh_token", refresh_token=token)

    def revoke(self, token):
        self._form("revoke", token=token)

    def device(self, scopes):
        return self._form("device_authorization", scope=" ".join(scopes))

    def poll(self, device_code):
        return self._form(
            "token",
            grant_type="urn:ietf:params:oauth:grant-type:device_code",
            device_code=device_code,
        )


def _sign(secret, prefix, raw):
    return (
        "sha256="
        + hmac.new(secret.encode(), prefix.encode() + raw, hashlib.sha256).hexdigest()
    )


def verify_delivery(secret, headers, raw, *, max_age=300):
    """Verify original bytes before parsing. Persist delivery IDs to deduplicate retries."""
    values = {k.lower(): v for k, v in headers.items()}
    ts = values["x-realmctl-timestamp"]
    ident = values["x-realmctl-delivery"]
    if (
        not re.fullmatch("[0-9a-f]{32}", ident)
        or not ts.isdigit()
        or abs(time.time() - int(ts)) > max_age
    ):
        raise ValueError("Invalid or expired delivery")
    if not hmac.compare_digest(
        _sign(secret, f"{ts}.{ident}.", raw), values["x-realmctl-signature"]
    ):
        raise ValueError("Invalid signature")
    data = json.loads(raw)
    if data.get("nonce", data.get("id")) != ident:
        raise ValueError("Delivery does not match payload")
    return data


def connector_response(secret, nonce, job):
    """Return (raw bytes, X-Realmctl-Signature) for the authenticated poll nonce."""
    raw = json.dumps(job, separators=(",", ":"), allow_nan=False).encode()
    return raw, _sign(secret, f"reply.{nonce}.", raw)
