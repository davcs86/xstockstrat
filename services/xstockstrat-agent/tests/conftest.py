"""Shared pytest fixtures for xstockstrat-agent tests."""

import ast
import pathlib
import sys
import threading
import types
from concurrent.futures import ThreadPoolExecutor
from types import SimpleNamespace

import pytest

# Claim sets for the derived-scope tests (feature 073/092). roles_to_access_scope maps
# admin→15, trader→11, viewer→1; only admin carries the ADMIN bit (0x04).
ADMIN = {"user_id": "u-1", "email": "a@b.c", "roles": ["admin"], "aud": "http://x"}
TRADER = {"user_id": "u-2", "email": "t@b.c", "roles": ["trader"], "aud": "http://x"}
VIEWER = {"user_id": "u-3", "email": "v@b.c", "roles": ["viewer"], "aud": "http://x"}

# Outer bound so a missing deadline fails instead of hanging.
HANG_GUARD_S = 10


def _ctx(claims: dict | None, *, with_request: bool = True):
    """A fake MCP Context whose request carries (or lacks) verified claims on its ASGI scope.

    Centralized here (feature 092, C-13) once test_tools.py became a second consumer of the
    builder test_config_tools.py had inline. Import: ``from tests.conftest import _ctx, ADMIN``.
    """
    from app.scopes import MCP_CLAIMS_SCOPE_KEY  # local import: gen path is set up below

    state = {MCP_CLAIMS_SCOPE_KEY: claims} if claims is not None else {}
    request = SimpleNamespace(scope={"state": state}) if with_request else None
    return SimpleNamespace(request_context=SimpleNamespace(request=request))


def catalog_tools() -> list[dict]:
    """The internal tool catalog as ``{name, description, inputSchema}`` dicts, read as the UI peer.

    Sync tests only: it runs its own event loop. Shared by every catalog-reading test (C-13).
    """
    import asyncio  # noqa: PLC0415

    from gen.agent.v1 import agent_pb2  # noqa: PLC0415
    from google.protobuf.json_format import MessageToDict  # noqa: PLC0415

    from app.catalog_service import UI_PEER_SAN, CatalogServicer  # noqa: PLC0415
    from app.main import create_server  # noqa: PLC0415

    def _abort(code, details):
        raise AssertionError(f"catalog RPC aborted: {code} {details}")

    context = SimpleNamespace(
        peer_identity_key=lambda: "x509_subject_alternative_name",
        peer_identities=lambda: [UI_PEER_SAN.encode()],
        abort=_abort,
    )
    servicer = CatalogServicer(create_server())
    response = asyncio.run(servicer.ListTools(agent_pb2.ListToolsRequest(), context))
    return [
        {
            "name": t.name,
            "description": t.description,
            "inputSchema": MessageToDict(t.input_schema),
        }
        for t in response.tools
    ]


def _rpc_error(code, details=""):
    """A grpc.aio.AioRpcError carrying ``code`` and ``details`` (shared test helper, C-13)."""
    from grpc.aio import AioRpcError, Metadata  # noqa: PLC0415

    return AioRpcError(code, Metadata(), Metadata(), details=details)


# The acceptance Background's application (feature 407, C-13: shared by the OAuth test files).
EXAMPLE_OAUTH_CLIENT = {
    "client_id": "oauthc_example",
    "redirect_uris": ["https://app.example/cb"],
    "client_name": "Example App",
}


def decode_txn(txn: str) -> dict:
    """The payload of a signed txn, without checking its signature."""
    import base64  # noqa: PLC0415
    import json  # noqa: PLC0415

    return json.loads(base64.urlsafe_b64decode(txn.rsplit(".", 1)[0]))


def start_authorization(tc, *, state="s-1", client=EXAMPLE_OAUTH_CLIENT, **params):
    """GET /oauth/authorize for ``client`` on ``tc`` (which keeps the cookie); returns the txn."""
    from unittest.mock import AsyncMock, patch  # noqa: PLC0415
    from urllib.parse import parse_qs, urlsplit  # noqa: PLC0415

    from app import client as agent_client  # noqa: PLC0415

    query = {
        "response_type": "code",
        "code_challenge_method": "S256",
        "client_id": client["client_id"],
        "redirect_uri": client["redirect_uris"][0],
        "code_challenge": "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM",
        "state": state,
        "resource": "https://xstockstrat.example.test/agent",
        **params,
    }
    with patch.object(agent_client, "get_oauth_client", AsyncMock(return_value=client)):
        response = tc.get("/oauth/authorize", params=query, follow_redirects=False)
    txn = parse_qs(urlsplit(response.headers.get("location", "")).query).get("txn", [None])[0]
    return SimpleNamespace(response=response, txn=txn, data=decode_txn(txn) if txn else None)


def session_token(**claims) -> str:
    """A first-party session JWT as identity mints it: no ``aud`` unless a case passes one."""
    import jwt  # noqa: PLC0415

    payload = {"user_id": "u-1", "exp": 4_102_444_800, **claims}
    return jwt.encode(payload, "session-token-test-key-0123456789abcdef", algorithm="HS256")


def tools_ast_nodes(node_type):
    """Yield (innermost enclosing function name, node) for every ``node_type`` in app/tools.py.

    The ``_grpc_error_message`` body is skipped. Shared by the deadline guard and the raise guard.
    """
    path = pathlib.Path(__file__).resolve().parents[1] / "app" / "tools.py"
    tree = ast.parse(path.read_text(encoding="utf-8"))

    def walk(node, fn_name):
        for child in ast.iter_child_nodes(node):
            name = fn_name
            if isinstance(child, ast.FunctionDef | ast.AsyncFunctionDef):
                if child.name == "_grpc_error_message":
                    continue
                name = child.name
            if isinstance(child, node_type):
                yield name, child
            yield from walk(child, name)

    yield from walk(tree, None)


def _setup_gen_path() -> None:
    """Register the proto gen directory as the 'gen' namespace package."""
    service_root = pathlib.Path(__file__).resolve().parents[1]
    proto_gen = (service_root / "../../packages/proto/gen/python").resolve()

    if not proto_gen.exists():
        return

    if str(proto_gen) not in sys.path:
        sys.path.insert(0, str(proto_gen))

    if "gen" not in sys.modules:
        gen_mod = types.ModuleType("gen")
        gen_mod.__path__ = [str(proto_gen)]
        gen_mod.__package__ = "gen"
        sys.modules["gen"] = gen_mod


_setup_gen_path()


@pytest.fixture(autouse=True)
def set_env(monkeypatch):
    monkeypatch.setenv("INGEST_ENDPOINT", "ingest-test:50055")
    monkeypatch.setenv("NOTIFY_ENDPOINT", "notify-test:50059")
    monkeypatch.setenv("ANALYSIS_ENDPOINT", "analysis-test:50056")
    # Feature 147: MCP_AGENT_SECRET is retired; the OAuth txn blob is signed with JWT_SECRET.
    monkeypatch.setenv("JWT_SECRET", "test-jwt-secret")
    monkeypatch.setenv("MCP_TRANSPORT", "stdio")
    monkeypatch.setenv("IDENTITY_ENDPOINT", "identity-test:50058")
    monkeypatch.setenv("CONFIG_ENDPOINT", "config-test:50060")
    # Feature 210: mtls.secure_channel is fail-closed — it raises unless MTLS_* are set. Dummy PEM
    # bytes satisfy grpc.ssl_channel_credentials at construction; channels are lazy, so mocked-stub
    # tests never handshake. (test_mtls.py's fail-closed test delenv's these in its own body.)
    monkeypatch.setenv("MTLS_CERT", "dev-cert")
    monkeypatch.setenv("MTLS_KEY", "dev-key")
    monkeypatch.setenv("MTLS_CA_CERT", "dev-ca")
    # Also patch module-level vars — they are read at import time so setenv alone has no effect on
    # tests that import the module before fixtures run.
    from app import client, oauth_server

    monkeypatch.setattr(client, "INGEST_ENDPOINT", "ingest-test:50055")
    monkeypatch.setattr(client, "NOTIFY_ENDPOINT", "notify-test:50059")
    monkeypatch.setattr(client, "ANALYSIS_ENDPOINT", "analysis-test:50056")
    monkeypatch.setattr(oauth_server, "JWT_SECRET", "test-jwt-secret")


@pytest.fixture(autouse=True)
def config_snapshots(monkeypatch):
    """Empty dial-free `agent`/`indicators` watchers, so the lifespan and policy reads never dial.

    Policy reads fall back to their code defaults; a test sets values with install_watcher.
    """
    import asyncio  # noqa: PLC0415

    from gen.config.v1 import config_pb2  # noqa: PLC0415

    from app.config import watcher  # noqa: PLC0415

    for ns in watcher.WATCHED_NAMESPACES:
        w = watcher.ConfigWatcher.__new__(watcher.ConfigWatcher)
        w.namespace = ns
        w._snapshot = config_pb2.ConfigSnapshot(namespace=ns, version="v1")
        w._snapshot_event = asyncio.Event()
        w._snapshot_event.set()
        monkeypatch.setitem(watcher._WATCHERS, ns, w)


@pytest.fixture(autouse=True)
def sso_mode_log_once():
    """Each test starts with an empty sso_mode log-once set (feature 345)."""
    from app import sso_mode  # noqa: PLC0415

    sso_mode._reset_log_once()


@pytest.fixture
def hung_config_server(monkeypatch):
    """Start an in-process ConfigService and point ``client.get_config_value`` at it (feature 247).

    ``start()`` (no args) hangs ``GetConfig`` until the caller's deadline expires;
    ``start(answer_after_s=…, values=…)`` answers a snapshot after that delay. The returned handle
    exposes ``port`` and ``entered`` (handler entries). Sync + threaded, unlike the ``grpc.aio``
    server in test_list_opportunities_deadline.py: ``TestClient``'s portal loop cannot serve a
    pytest-loop-bound aio server.
    """
    import grpc  # noqa: PLC0415
    from gen.config.v1 import config_pb2, config_pb2_grpc  # noqa: PLC0415

    from app import client  # noqa: PLC0415

    stop = threading.Event()
    servers = []

    def start(*, answer_after_s: float | None = None, values: dict | None = None):
        lock = threading.Lock()
        counter = {"entered": 0}

        class _Config(config_pb2_grpc.ConfigServiceServicer):
            def GetConfig(self, request, context):  # noqa: N802
                with lock:
                    counter["entered"] += 1
                if answer_after_s is None:
                    while context.is_active() and not stop.is_set():
                        stop.wait(0.05)
                    return config_pb2.ConfigSnapshot()
                stop.wait(answer_after_s)
                return config_pb2.ConfigSnapshot(
                    namespace=request.namespace, version="1", values=values or {}
                )

        server = grpc.server(ThreadPoolExecutor(max_workers=8))
        config_pb2_grpc.add_ConfigServiceServicer_to_server(_Config(), server)
        port = server.add_insecure_port("127.0.0.1:0")
        server.start()
        servers.append(server)

        monkeypatch.setattr(client, "CONFIG_ENDPOINT", f"127.0.0.1:{port}")
        monkeypatch.setattr(
            client.mtls, "secure_channel", lambda ep, _svc: grpc.aio.insecure_channel(ep)
        )

        class _Handle:
            def __init__(self) -> None:
                self.port = port

            @property
            def entered(self) -> int:
                with lock:
                    return counter["entered"]

        return _Handle()

    yield start
    stop.set()
    for server in servers:
        server.stop(0).wait()


@pytest.fixture
def hung_backend(monkeypatch):
    """Start an in-process gRPC server that serves ANY method and point one endpoint at it (273).

    ``start(endpoint_attr, *, module=None, answers=None)`` redirects ``module.<endpoint_attr>``
    (default module ``app.client``). Per method name, ``answers`` maps to ``(delay_s, msg)`` (answer
    ``msg`` after the delay), ``(delay_s, msg, trailers)`` (also set ``trailers`` as trailing
    metadata) or ``(delay_s, grpc.StatusCode[, details])`` (abort after the delay, with ``details``
    as the status message, default ``rejected``); an absent method hangs
    until the caller's deadline. The handle exposes ``port``, ``calls`` (a list of
    ``(method, metadata_dict)``) and ``entered``. Config paths keep 247's ``hung_config_server``
    (typed ConfigService); this fixture serves every other service, untyped (raw bytes).
    """
    import grpc  # noqa: PLC0415

    from app import client  # noqa: PLC0415

    stop = threading.Event()
    servers = []

    def start(endpoint_attr: str, *, module=None, answers: dict | None = None):
        lock = threading.Lock()
        calls: list[tuple[str, dict]] = []
        replies = answers or {}

        def _handle(method: str, context) -> bytes:
            with lock:
                calls.append((method, dict(context.invocation_metadata())))
            reply = replies.get(method)
            if reply is None:
                while context.is_active() and not stop.is_set():
                    stop.wait(0.05)
                return b""
            delay_s, outcome, *rest = reply
            stop.wait(delay_s)
            if isinstance(outcome, grpc.StatusCode):
                context.abort(outcome, rest[0] if rest else "rejected")
            if rest:
                context.set_trailing_metadata(rest[0])
            return outcome.SerializeToString()

        class _AnyMethod(grpc.GenericRpcHandler):
            def service(self, details):
                method = details.method.rsplit("/", 1)[-1]
                return grpc.unary_unary_rpc_method_handler(lambda _req, ctx: _handle(method, ctx))

        server = grpc.server(ThreadPoolExecutor(max_workers=8))
        server.add_generic_rpc_handlers((_AnyMethod(),))
        port = server.add_insecure_port("127.0.0.1:0")
        server.start()
        servers.append(server)

        monkeypatch.setattr(module or client, endpoint_attr, f"127.0.0.1:{port}")
        monkeypatch.setattr(
            client.mtls, "secure_channel", lambda ep, _svc: grpc.aio.insecure_channel(ep)
        )

        class _Handle:
            def __init__(self) -> None:
                self.port = port
                self.calls = calls

            @property
            def entered(self) -> int:
                with lock:
                    return len(calls)

        return _Handle()

    yield start
    stop.set()
    for server in servers:
        server.stop(0).wait()


@pytest.fixture
def bound_admin():
    """Bind ADMIN as the outbound caller, as CallerPropagationMiddleware does at the edge."""
    from app import client  # local import: gen path is set up above
    from app.scopes import roles_to_access_scope

    token = client.set_caller(ADMIN["user_id"], roles_to_access_scope(ADMIN["roles"]), "trace-241")
    try:
        yield
    finally:
        client.reset_caller(token)


def credentialed_source(**overrides) -> dict:
    """A signal source with has_credentials=True (feature 093, C-13 shared fixture).

    Consumed by both extract-tool tests to exercise the "credentials required → RuntimeError"
    branch, which the default (has_credentials=False) `_SOURCES` fixtures never reach.
    """
    src = {
        "slug": "cred_src",
        "display_name": "Credentialed Source",
        "source_type": "mediated_authenticated_website",
        "config_json": {"url": "https://gated.example.com"},
        "has_credentials": True,
    }
    src.update(overrides)
    return src


@pytest.fixture
def otel_reset(monkeypatch):
    """Isolate a test calling init_telemetry: the OTel providers are set-once per process."""
    import logging

    from opentelemetry import metrics, trace
    from opentelemetry._logs import _internal as logs_internal
    from opentelemetry.instrumentation.grpc import (
        GrpcAioInstrumentorClient,
        GrpcAioInstrumentorServer,
    )
    from opentelemetry.metrics import _internal as metrics_internal
    from opentelemetry.util._once import Once

    monkeypatch.setattr(trace, "_TRACER_PROVIDER_SET_ONCE", Once())
    monkeypatch.setattr(trace, "_TRACER_PROVIDER", None)
    monkeypatch.setattr(metrics_internal, "_METER_PROVIDER_SET_ONCE", Once())
    monkeypatch.setattr(metrics_internal, "_METER_PROVIDER", None)
    monkeypatch.setattr(logs_internal, "_LOGGER_PROVIDER_SET_ONCE", Once())
    monkeypatch.setattr(logs_internal, "_LOGGER_PROVIDER", None)
    monkeypatch.setenv("NO_PROXY", "127.0.0.1")
    monkeypatch.setenv("no_proxy", "127.0.0.1")
    monkeypatch.setattr(GrpcAioInstrumentorClient, "instrument", lambda self, **kw: None)
    monkeypatch.setattr(GrpcAioInstrumentorServer, "instrument", lambda self, **kw: None)
    root = logging.getLogger()
    handlers_before = list(root.handlers)
    yield
    for h in list(root.handlers):
        if h not in handlers_before:
            root.removeHandler(h)
    for provider in (
        trace.get_tracer_provider(),
        metrics.get_meter_provider(),
        logs_internal.get_logger_provider(),
    ):
        if hasattr(provider, "shutdown"):
            provider.shutdown()


@pytest.fixture
def metric_reader(otel_reset):
    """Global MeterProvider backed by an in-memory reader."""
    from opentelemetry import metrics
    from opentelemetry.sdk.metrics import MeterProvider
    from opentelemetry.sdk.metrics.export import InMemoryMetricReader

    reader = InMemoryMetricReader()
    metrics.set_meter_provider(MeterProvider(metric_readers=[reader]))
    return reader


def _rsa_signer(kid: str):
    from cryptography.hazmat.primitives.asymmetric import rsa  # noqa: PLC0415
    from jwt.algorithms import RSAAlgorithm  # noqa: PLC0415

    private = rsa.generate_private_key(public_exponent=65537, key_size=2048)
    jwk = RSAAlgorithm.to_jwk(private.public_key(), as_dict=True)
    jwk.update({"kid": kid, "alg": "RS256", "use": "sig"})
    return private, jwk


@pytest.fixture(scope="session")
def sso_keys():
    """Issuer signing keys (feature 345, C-13): `jwk`/`jwks`, and `mint(**claims)` signing RS256
    with `kid` and `typ=at+jwt`; `rotated_jwk` is a second key under the same `kid`."""
    import jwt  # noqa: PLC0415

    kid = "test-kid-1"
    private, jwk = _rsa_signer(kid)
    rotated_private, rotated_jwk = _rsa_signer(kid)
    signers = {"primary": private, "rotated": rotated_private}

    def mint(*, headers: dict | None = None, signer: str = "primary", **claims) -> str:
        hdr = {"kid": kid, "typ": "at+jwt", **(headers or {})}
        return jwt.encode(claims, signers[signer], algorithm="RS256", headers=hdr)

    return SimpleNamespace(
        kid=kid,
        jwk=jwk,
        jwks={"keys": [jwk]},
        rotated_jwk=rotated_jwk,
        mint=mint,
    )


SSO_ISSUER = "https://auth.example.test"


@pytest.fixture
def oidc_mode(monkeypatch, sso_keys):
    """`oidc` mode against a respx-mocked issuer (feature 345, C-13; three consumers).

    Installs `identity` auth.mode=oidc and `agent` oidc.issuer, serves discovery + `sso_keys`' JWKS,
    and resets the jwks/sso_auth caches. `claims(**over)` builds a valid access-token payload."""
    import asyncio  # noqa: PLC0415
    import time  # noqa: PLC0415

    import httpx  # noqa: PLC0415
    import respx  # noqa: PLC0415

    from app import jwks, sso_auth  # noqa: PLC0415
    from tests.test_config_watcher import install_watcher  # noqa: PLC0415

    def install(namespace: str, **values):
        # The lifespan waits on every watcher's snapshot event (watch_core.wait_for_snapshot).
        w = install_watcher(monkeypatch, namespace, **values)
        w._snapshot_event = asyncio.Event()
        w._snapshot_event.set()
        return w

    install("identity", **{"auth.mode": "oidc"})
    install("agent", **{"oidc.issuer": SSO_ISSUER})
    jwks._reset_for_tests()
    sso_auth._reset_for_tests()

    def claims(**over):
        base = {
            "iss": SSO_ISSUER,
            "sub": "sso-subject-1",
            "aud": sso_auth.AGENT_PUBLIC_URL,
            "exp": int(time.time()) + 600,
            "scp": ["xstockstrat.read", "xstockstrat.write"],
        }
        base.update(over)
        return {k: v for k, v in base.items() if v is not None}

    with respx.mock(assert_all_called=False) as mock:
        disc = mock.get(f"{SSO_ISSUER}/.well-known/openid-configuration").mock(
            return_value=httpx.Response(
                200, json={"issuer": SSO_ISSUER, "jwks_uri": f"{SSO_ISSUER}/jwks.json"}
            )
        )
        keys = mock.get(f"{SSO_ISSUER}/jwks.json").mock(
            return_value=httpx.Response(200, json=sso_keys.jwks)
        )
        yield SimpleNamespace(
            issuer=SSO_ISSUER,
            discovery=disc,
            jwks=keys,
            keys=sso_keys,
            claims=claims,
            token=lambda **over: sso_keys.mint(**claims(**over)),
            install=install,
        )
    jwks._reset_for_tests()
    sso_auth._reset_for_tests()
